package handlers

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"atproto/bsky"
	"atproto/data/repositories"

	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/ratelimit"

	"github.com/labstack/echo/v4"
)

// Bringing here whoever follows one on Bluesky already.
//
// Somebody who connects their account, or a channel's, may have hundreds
// of followers on Bluesky, and here has none of them. Whoever follows the
// account from then on is found among what it is told of (reactions.go)
// and becomes a follower here; whoever followed it before is not, since
// only the latest of what it was told is read. This reads the whole list,
// once, when asked, and makes each of them a follower here.
//
// Nothing is assumed: each follow is the follower's own record on Bluesky,
// made by them, and what is kept here is checked against Bluesky now and
// then (verify.go), so that whoever stops following there stops here too.
// Nothing is written to Bluesky, and nobody is told of each follow: they
// come in hundreds, and the person asked for them.
//
// It is done after the answer, one account at a time: each is kept, with
// its picture, but none of its posts are read, since nobody here is the
// readier to read them for being followed by them.

const (
	// The most followers brought here when the operator says nothing
	// (`ATPROTO_FOLLOWERS_MOST`), the ones who followed most lately: each
	// is a profile kept, with its picture, and ten thousand at once would
	// weigh on a small server (the user, 2026-12-12). Larger lists, and
	// leaving out accounts that look like spam, are roadmap row 212 of
	// anahita-web.
	followersMost = 1000
	// A pause between one and the next, so that the keeping of each one's
	// picture is spread out.
	followersPause = 100 * time.Millisecond
)

// How often somebody may ask for it.
var followersLimit = ratelimit.Limit{Max: 3, Window: time.Hour}

// FollowersPreview says how many follow the account on Bluesky, before
// they are brought here.
type FollowersPreview struct {
	// How many accounts follow it on Bluesky.
	Followers int `json:"followers"`
	// The most brought here in one go.
	Most int `json:"most"`
}

// ImportFollowersPreview says what bringing them here would do: how many
// follow the viewer's Bluesky account, or, with `profile_id`, a channel's
// they look after.
func (h *Handlers) ImportFollowersPreview(c echo.Context) error {
	account, err := h.followersOf(c)
	if account == nil {
		return err
	}

	ctx, cancel := context.WithTimeout(c.Request().Context(), 2*bsky.Timeout)
	defer cancel()

	profile, err := h.Bluesky.Profile(ctx, account.DID)
	if err != nil {
		log.Printf("how many follow %s on Bluesky: %v", account.Handle, err)
		return refuse(c, http.StatusBadGateway, errConnectFailed)
	}
	return c.JSON(http.StatusOK, FollowersPreview{
		Followers: profile.FollowersCount,
		Most:      h.followersMost(),
	})
}

// ImportFollowers makes whoever follows the account on Bluesky a follower
// here.
func (h *Handlers) ImportFollowers(c echo.Context) error {
	account, err := h.followersOf(c)
	if account == nil {
		return err
	}
	viewer := getViewer(c)
	if h.running(partFollowers, account.PersonID) {
		return refuse(c, http.StatusConflict, errImportRunning)
	}
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "atproto_import_followers", fmt.Sprint(viewer.ID), followersLimit) {
		return refuse(c, http.StatusTooManyRequests, errConnectLimit)
	}

	ctx, cancel := context.WithTimeout(c.Request().Context(), 3*bsky.Timeout)
	defer cancel()

	// The first page is read now, to say whether there is anything to do,
	// and the count, to say how far it has got.
	first, next, err := h.Bluesky.Followers(ctx, account.DID, "")
	if err != nil {
		log.Printf("who follows %s on Bluesky: %v", account.Handle, err)
		return refuse(c, http.StatusBadGateway, errConnectFailed)
	}
	most, total := h.followersMost(), 0
	if profile, err := h.Bluesky.Profile(ctx, account.DID); err == nil {
		total = min(profile.FollowersCount, most)
	}

	run := h.beginImport(partFollowers, account.PersonID, viewer.ID, total)
	h.later(func() { h.importFollowers(account, first, next, most, run) })
	return c.JSON(http.StatusAccepted, ImportStarted{Started: true, Limit: most})
}

// followersMost is how many followers are brought here at most: the
// operator's number, or 1,000.
func (h *Handlers) followersMost() int {
	if h.FollowersMost > 0 {
		return h.FollowersMost
	}
	return followersMost
}

// followersOf is the connected account whose followers are meant: the
// viewer's, or a channel's they look after. Nil when it is not, the
// refusal written, with what writing it returned.
func (h *Handlers) followersOf(c echo.Context) (*repositories.Account, error) {
	if !h.canWrite() || h.FollowEdges == nil || h.Relations == nil {
		return nil, refuse(c, http.StatusNotFound, errConnectOff)
	}
	whom, status := h.whose(c)
	if status != 0 {
		return nil, refuse(c, status, errConnectNotYours)
	}
	account := h.connected(whom)
	if account == nil {
		return nil, refuse(c, http.StatusConflict, errImportNotConnected)
	}
	return account, nil
}

// importFollowers makes each account of the list a follower here, page by
// page, and no more than `most` of them.
func (h *Handlers) importFollowers(account *repositories.Account, page []bsky.Profile, next string, most int, run *importRun) {
	followed, err := h.Nodes.Read(account.PersonID)
	if err != nil || followed == nil || followed.ID == 0 {
		run.stop()
		return
	}

	done, added := 0, 0
	for {
		for i := range page {
			if done >= most {
				log.Printf("%d more of %s's followers on Bluesky follow here, of the first %d", added, account.Handle, done)
				run.end()
				return
			}
			done++
			now := h.importFollower(followed, &page[i])
			run.step(now)
			if now {
				added++
				if h.Settle > 0 {
					time.Sleep(followersPause)
				}
			}
		}
		if next == "" {
			break
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*bsky.Timeout)
		page, next, err = h.Bluesky.Followers(ctx, account.DID, next)
		cancel()
		if err != nil {
			log.Printf("who follows %s on Bluesky, further on: %v", account.Handle, err)
			run.stop()
			return
		}
	}
	log.Printf("%d more of %s's followers on Bluesky follow here, of %d", added, account.Handle, done)
	run.end()
}

// importFollower makes one account a follower here, quietly, and says
// whether it did. Left out: somebody on a server refused here or by the
// followed profile, somebody it blocks, whoever follows it here already,
// and somebody here who connected that account, whose follow, if any, is
// made here.
func (h *Handlers) importFollower(followed *entities.AnahitaNode, profile *bsky.Profile) bool {
	if !bsky.ValidDID(profile.DID) || h.refused(strings.ToLower(profile.Handle)) || h.refusedAccount(profile.DID) {
		return false
	}
	node, err := h.keep(profile)
	if err != nil || node == nil {
		return false
	}

	relation, err := h.Relations.Read(followed.ID, node.ID)
	if err != nil || (relation != nil && (relation.IsLeading || relation.IsBlocking || relation.IsServerBlocked)) {
		return false
	}

	viewer := entities.NewViewer()
	viewer.ID = node.ID
	add := services.NewSocialgraphFollowRequest().Add
	add.Source, add.Target, add.Viewer = node, followed, viewer
	add.Quiet = true
	if err := h.FollowEdges.Add(add); err != nil {
		log.Printf("%s following %s here: %v", node.Alias, followed.Alias, err)
		return false
	}
	return true
}
