package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"atproto/bsky"
	"atproto/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"

	"github.com/labstack/echo/v4"
)

// quietFollows keeps the follows made, and whether each was quiet.
type quietFollows struct {
	fakeFollows
	loud map[string]bool
}

func (f quietFollows) Add(req *services.SocialgraphFollowAddRequest) error {
	if !req.Quiet {
		f.loud[fmt.Sprint(req.Source.ID, ">", req.Target.ID)] = true
	}
	return f.fakeFollows.Add(req)
}

// THE RULE THIS GUARDS: whoever follows somebody's Bluesky account becomes
// their follower here, once, quietly, and nobody refused or blocked does.
func TestFollowersOnBlueskyFollowHere(t *testing.T) {
	w, _ := writingWorld(t)
	graph := &fakeGraph{likes: map[string]bool{}, follows: map[string]bool{}, blocked: map[string]bool{}}
	follows := quietFollows{fakeFollows: fakeFollows{fakeGraph: graph}, loud: map[string]bool{}}
	w.h.FollowEdges, w.h.Relations = follows, fakeRelations{fakeGraph: graph}
	w.h.Blocks = fakeBlocks{"refused.example": true}
	w.connect()
	account := w.h.connected(anaID)

	const carolDID, daveDID = "did:plc:dddddddddddddddddddddddd", "did:plc:ffffffffffffffffffffffff"
	alice, _ := w.actors.ReadByDID(aliceDID)
	// Alice follows her here already.
	graph.follows[fmt.Sprint(alice.NodeID, ">", anaID)] = true
	w.bluesky.followers = map[string][]bsky.Profile{
		anaDID + "|": {
			{DID: aliceDID, Handle: "alice.bsky.social"},
			{DID: bobDID, Handle: "bob.bsky.social", DisplayName: "Bob"},
			{DID: "did:plc:eeeeeeeeeeeeeeeeeeeeeeee", Handle: "eve.refused.example"},
			{DID: daveDID, Handle: "dave.bsky.social"},
			{DID: "not-a-did", Handle: "x.example"},
		},
		anaDID + "|next": {{DID: carolDID, Handle: "carol.bsky.social"}},
	}
	// She blocks Dave, whom Bluesky still lists.
	if _, err := w.h.keep(&bsky.Profile{DID: daveDID, Handle: "dave.bsky.social"}); err != nil {
		t.Fatal(err)
	}
	dave := w.keptAt("at://" + daveDID)
	graph.blocked[fmt.Sprint(anaID, ">", dave.ID)] = true

	first, next, _ := w.bluesky.Followers(context.Background(), anaDID, "")
	w.h.importFollowers(account, first, next, followersMost, nil)

	bob, carol := w.keptAt("at://"+bobDID), w.keptAt("at://"+carolDID)
	if bob == nil || carol == nil {
		t.Fatal("her followers there were not kept")
	}
	// Bob and Carol, on the second page, follow her now; Alice did already.
	if !graph.follows[fmt.Sprint(bob.ID, ">", anaID)] || !graph.follows[fmt.Sprint(carol.ID, ">", anaID)] || len(graph.follows) != 3 {
		t.Errorf("follows %v", graph.follows)
	}
	if graph.follows[fmt.Sprint(dave.ID, ">", anaID)] {
		t.Error("somebody she blocks follows her")
	}
	if w.keptAt("at://did:plc:eeeeeeeeeeeeeeeeeeeeeeee") != nil {
		t.Error("somebody on a refused server was kept")
	}
	// Nobody is told of each: they come in hundreds.
	if len(follows.loud) != 0 {
		t.Errorf("told of %v", follows.loud)
	}
	// She follows none of them for it.
	if graph.follows[fmt.Sprint(anaID, ">", bob.ID)] {
		t.Error("she was made to follow a follower")
	}

	// Asked again, nobody follows twice.
	w.h.importFollowers(account, first, next, followersMost, nil)
	if len(graph.follows) != 3 {
		t.Errorf("follows after a second time: %v", graph.follows)
	}
}

// THE RULE THIS GUARDS: a channel's followers on Bluesky are brought in by
// one of its administrators, and only by one.
func TestAChannelsFollowersOnBluesky(t *testing.T) {
	w, _ := writingWorld(t)
	w.nodes.kept = append(w.nodes.kept, &entities.AnahitaNode{
		ID: gardenID, Type: constants.NodeActorChannelEntityType, Alias: "garden", Enabled: true, Access: "public",
	})
	graph := &fakeGraph{likes: map[string]bool{}, follows: map[string]bool{}, blocked: map[string]bool{}}
	w.h.FollowEdges = fakeFollows{fakeGraph: graph}
	w.h.Relations = adminRelations{fakeRelations: fakeRelations{fakeGraph: graph}, admins: map[int64]int64{gardenID: anaID}}
	w.accounts.kept[gardenID] = &repositories.Account{PersonID: gardenID, DID: "did:plc:garden", Handle: "garden.example.org", PDS: anaPDS, Refresh: "enc(refresh)"}
	// Bluesky counts 626, and lists three: the rest deactivated, deleted
	// or suspended.
	w.bluesky.profiles["did:plc:garden"] = &bsky.Profile{DID: "did:plc:garden", Handle: "garden.example.org", FollowersCount: 626}
	w.bluesky.followers = map[string][]bsky.Profile{
		"did:plc:garden|":     {{DID: aliceDID, Handle: "alice.bsky.social"}, {DID: bobDID, Handle: "bob.bsky.social"}},
		"did:plc:garden|next": {{DID: "did:plc:dddddddddddddddddddddddd", Handle: "carol.bsky.social"}},
	}

	preview := func(viewerID int64, profile string) (int, FollowersPreview) {
		req := httptest.NewRequest(http.MethodGet, "/atproto/settings/import-followers?profile_id="+profile, nil)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		viewer := entities.NewViewer()
		viewer.ID, viewer.Authenticated = viewerID, true
		c.Set(constants.ViewerContextKey, viewer)
		_ = w.h.ImportFollowersPreview(c)
		found := FollowersPreview{}
		_ = json.Unmarshal(rec.Body.Bytes(), &found)
		return rec.Code, found
	}

	if code, found := preview(anaID, "900"); code != http.StatusOK || found.Followers != 3 || found.More || found.Counted != 626 || found.Most != followersMost {
		t.Errorf("an administrator: %d %+v", code, found)
	}
	// The operator's number, when there is one.
	w.h.FollowersMost = 250
	if _, found := preview(anaID, "900"); found.Most != 250 {
		t.Errorf("most with ATPROTO_FOLLOWERS_MOST=250: %d", found.Most)
	}
	// More listed than the most: so many, and more.
	w.h.FollowersMost = 2
	if _, found := preview(anaID, "900"); found.Followers != 2 || !found.More {
		t.Errorf("more than the most: %+v", found)
	}
	w.h.FollowersMost = 0
	if code, _ := preview(8, "900"); code != http.StatusForbidden {
		t.Errorf("somebody who does not look after it: %d", code)
	}
}
