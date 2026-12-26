package handlers

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/fetch"
	"activitypub/httpsig"
	"activitypub/keys"
	"activitypub/remote"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/federation"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"

	"anahita-libs/videos"

	"github.com/labstack/echo/v4"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type rsaKey = rsa.PrivateKey

// The inbox: where other servers send what somebody did.
//
// IT IS THE ONE DOOR IN THIS INSTALLATION THAT ANYBODY ON THE INTERNET MAY
// KNOCK AT, WITH ANYTHING. So nothing that arrives is acted on, or even
// read for what it says, until it is known who sent it:
//
//  1. it must be signed, and the signature must check against the key of
//     whoever it names, fetched from that person's own server;
//  2. the person the message says did the thing must be the one who signed
//     it. Nobody is believed about what somebody else did;
//  3. only then is it read, and only the few things this installation
//     understands are done. Everything else is taken and ignored.

// The most of a message that is read. One that follows somebody is a few
// hundred bytes; a long post with its attachments listed, a few kilobytes.
const inboxMaxBytes = 1 << 20

// How much one address may send. A busy server sends a great deal, to one
// inbox for everybody here; this is well above that and well below what it
// takes to keep this service from anything else.
var inboxLimit = ratelimit.Limit{Max: 600, Window: time.Minute}

// Inbox takes what another server sends.
func (h *Handlers) Inbox(c echo.Context) error {
	if ok, _ := h.siteFederates(); !ok {
		return c.NoContent(http.StatusNotFound)
	}

	req := c.Request()

	// So much from one address in a minute, and no more: nothing here is
	// cheap enough to do for whoever asks as often as they like. Counted
	// before anything is read.
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "activitypub_inbox", c.RealIP(), inboxLimit) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	body, err := io.ReadAll(io.LimitReader(req.Body, inboxMaxBytes+1))
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	if len(body) > inboxMaxBytes {
		return c.NoContent(http.StatusRequestEntityTooLarge)
	}

	sig, err := httpsig.ParseIncoming(req)
	if err != nil {
		return c.NoContent(http.StatusUnauthorized)
	}

	var activity ap.Activity
	if err := json.Unmarshal(body, &activity); err != nil || activity.Type == "" || activity.ActorID() == "" {
		return c.NoContent(http.StatusBadRequest)
	}
	activity.Raw = body

	// A server that is refused is not listened to, and is not asked for
	// anything either: its key is not fetched.
	if h.Blocks != nil && (h.Blocks.IsBlocked(hostOf(sig.KeyID)) || h.Blocks.IsBlocked(hostOf(activity.ActorID()))) {
		return c.NoContent(http.StatusForbidden)
	}
	// Nor is an account refused by itself: what it sends is the activity's
	// actor's, which is checked against who signed it below.
	if h.accountRefused(activity.ActorID()) {
		return c.NoContent(http.StatusForbidden)
	}

	// Somebody saying they are gone, whom nobody here ever heard of. A
	// large server tells every server it knows each time an account is
	// closed; nearly all of those are strangers here. There is nothing to
	// remove, so there is nothing to check, and their server (which no
	// longer has their key to give) is not asked.
	if activity.Type == "Delete" && activity.ObjectID() == activity.ActorID() {
		if kept, err := h.Actors.ReadByURI(activity.ActorID()); err == nil && kept == nil {
			return c.NoContent(http.StatusAccepted)
		}
	}

	ctx, cancel := context.WithTimeout(req.Context(), 3*fetch.Timeout)
	defer cancel()

	from, err := h.signedBy(ctx, req, body, sig)
	if err != nil {
		log.Printf("inbox: %s from %q refused: %v", activity.Type, sig.KeyID, err)
		return c.NoContent(http.StatusUnauthorized)
	}
	// Nobody is believed about what somebody else did.
	if from.ID != activity.ActorID() {
		log.Printf("inbox: %s signed by %s says it was done by %s", activity.Type, from.ID, activity.ActorID())
		return c.NoContent(http.StatusUnauthorized)
	}

	switch activity.Type {
	case "Follow":
		err = h.followed(ctx, from, &activity)
	case "Undo":
		// A reaction to a message taken back (messages_reactions.go), by
		// the id of what it takes back, quoted or not.
		undone := activity.ObjectID()
		if inner := activity.Inner(); inner != nil {
			undone = inner.ID
		}
		var handled bool
		if handled, err = h.reactionUndone(ctx, from, undone); handled || err != nil {
			break
		}
		if inner := activity.Inner(); inner != nil && inner.Type == "Follow" {
			err = h.unfollowed(from, inner)
		} else if inner != nil && inner.Type == "Like" {
			err = h.unliked(ctx, from, inner)
		} else if inner != nil && inner.Type == "Announce" {
			err = h.unannounced(from, inner)
		} else if inner == nil || inner.Type == "Accept" || inner.Type == "TentativeAccept" {
			// An answer to an event here taken back (events_answers.go).
			_, err = h.eventAnswerUndone(from, inner, activity.ObjectID())
		}
	case "Like", "EmojiReact":
		// A reaction to a message (messages_reactions.go), which is no
		// like: else a like of a post here. An emoji reaction to a post
		// is not kept.
		var handled bool
		if handled, err = h.receivedReaction(ctx, from, &activity, body); !handled && err == nil && activity.Type == "Like" {
			err = h.liked(ctx, from, &activity)
		}
	case "Announce":
		err = h.announced(ctx, from, &activity)
	case "Accept", "TentativeAccept", "Reject":
		// An event here answered (roadmap row 200), a quote of theirs
		// answered (roadmap row 156), or a follow.
		if h.isEventAnswer(&activity) {
			err = h.eventAnswered(ctx, from, &activity)
		} else if activity.Type == "TentativeAccept" {
			// Nothing else is answered maybe.
		} else if h.isQuoteAnswer(&activity) {
			err = h.quoteAnswered(ctx, from, &activity, activity.Type == "Accept")
		} else {
			err = h.answered(from, &activity, activity.Type == "Accept")
		}
	case "QuoteRequest":
		// Somebody there asking to quote a post here (roadmap row 156).
		if h.Quotes != nil {
			err = h.quoteRequested(ctx, from, body)
		}
	case "Update":
		// Themselves: their name, their words about themselves, their key.
		if activity.ObjectID() == from.ID {
			err = h.refreshed(ctx, from)
		} else if isCollectionObject(&activity) {
			// A collection of theirs, or a timeline (collections_in.go).
			err = h.receivedCollection(from, activity.ObjectID())
		} else if ap.IsEventObject(&activity) {
			// An event of theirs (events_in.go).
			err = h.eventReceived(ctx, from, &activity)
		} else {
			err = h.received(ctx, from, &activity)
		}
	case "Create":
		if isCollectionObject(&activity) {
			err = h.receivedCollection(from, activity.ObjectID())
		} else if ap.IsEventObject(&activity) {
			err = h.eventReceived(ctx, from, &activity)
		} else {
			err = h.received(ctx, from, &activity)
		}
	case "Add":
		// A post put in a collection of theirs kept here.
		err = h.collectionChangedThere(from, &activity)
	case "Delete":
		err = h.withdrawn(from, &activity)
	case "Remove":
		// Their post, taken out of a collection here (roadmap row 66), or
		// one taken out of a collection of theirs kept here.
		err = h.removedThere(ctx, from, &activity)
	case "Move":
		// Their account, moved to another (moving.go).
		err = h.moved(ctx, from, &activity)
	case "Flag":
		// A report, from that server, of somebody or something here
		// (reports_in.go).
		err = h.flagged(ctx, from, body)
	}
	if err != nil {
		// Ours to have done and not done. The sender tries again.
		log.Printf("inbox: %s from %s: %v", activity.Type, from.ID, err)
		return c.NoContent(http.StatusServiceUnavailable)
	}

	// Taken. Whether anything was done with it is not the sender's to know.
	return c.NoContent(http.StatusAccepted)
}

// signedBy says who signed a request, having checked that they did.
//
// The key is the one kept for them when they are known, and otherwise the
// one their own server gives for them now. A signature that fails against a
// kept key is tried once more against a fresh one: people's keys do change,
// and a kept one that is out of date must not shut them out for good.
func (h *Handlers) signedBy(ctx context.Context, req *http.Request, body []byte, sig *httpsig.Incoming) (*remote.Actor, error) {
	if h.Site.IsOurs(sig.KeyID) {
		return nil, errors.New("signed in the name of this installation")
	}

	now := time.Now()

	if kept, err := h.Actors.ReadByKeyID(sig.KeyID); err == nil && kept != nil {
		if key, err := keys.ParsePublic(kept.PublicKey); err == nil {
			if err := sig.Verify(req, body, key, now); err == nil {
				return &remote.Actor{
					ID: kept.URI, Inbox: kept.Inbox, SharedInbox: kept.SharedInbox,
					KeyID: kept.KeyID, PublicKeyPEM: kept.PublicKey, Locked: kept.Locked,
				}, nil
			} else if !errors.Is(err, httpsig.ErrBadSignature) {
				// Wrong for a reason a new key would not mend.
				return nil, err
			}
		}
	}

	// Their key from their own server: the one in `publicKey`, or, signed
	// with RFC 9421, one of their Multikeys (Ed25519, ML-DSA-44), which is
	// read afresh each time and not kept.
	owner, err := remote.KeyOwner(ctx, h.Fetcher, sig.KeyID)
	if err != nil {
		return nil, err
	}
	actor, err := remote.Fetch(ctx, h.Fetcher, owner, h.Site.IsOurs)
	if err != nil {
		return nil, err
	}
	key := actor.Key(sig.KeyID)
	if key == nil {
		return nil, errors.New("the key named is not one its owner has")
	}
	if err := sig.Verify(req, body, key, now); err != nil {
		return nil, err
	}
	return actor, nil
}

// followed is somebody elsewhere asking to follow somebody here.
func (h *Handlers) followed(ctx context.Context, from *remote.Actor, activity *ap.Activity) error {
	if activity.ID == "" || len(activity.ID) > 512 {
		return nil
	}

	// Who they asked to follow: somebody here, who is on the fediverse.
	person := h.federating(h.personByUUID(h.addresses.UUIDOf(activity.ObjectID())))
	if person == nil {
		return nil
	}

	follower, err := h.known(ctx, from)
	if err != nil {
		return err
	}
	actor := h.addresses.Actor(person.UUID)

	relation, err := h.Relations.Read(person.ID, follower.ID)
	if err != nil {
		return err
	}

	// Somebody the person here has blocked is told no, and so is somebody
	// on a server they blocked (roadmap row 152).
	if relation != nil && (relation.IsBlocking || relation.IsServerBlocked) {
		return h.send(ctx, person.ID, from.Inbox,
			ap.NewReject(h.addresses.Activity(newUUID()), actor, from.ID, activity.ID), "reject:"+activity.ID)
	}

	follow := &repositories.Follow{
		LocalID: person.ID, RemoteID: follower.ID, Direction: repositories.FollowIn,
		ActivityID: activity.ID, State: repositories.FollowAccepted,
	}
	viewer := entities.NewViewer()
	viewer.ID = follower.ID

	already := relation != nil && relation.IsLeading
	waiting := relation != nil && relation.HasRequested

	switch {
	case already:
		// Asked again by somebody who follows already: told yes again.

	case waiting:
		// Asked again while the group's admins have not answered: still
		// waiting, under the newest Follow, which is the one answered.
		follow.State = repositories.FollowPending
		return h.Follows.Add(follow)

	case h.Blocks != nil && h.Blocks.IsLimited(hostOf(from.ID)):
		// From a server this one limits (roadmap row 210): asked, whoever
		// is followed, and answered when they approve it or decline it
		// (requestAnswered).
		add := services.NewSocialgraphFollowRequest().Add
		add.Source, add.Target, add.Viewer = follower, person, viewer
		add.IsFollowRequest = true
		if err := h.FollowEdges.Add(add); err != nil {
			return err
		}
		follow.State = repositories.FollowPending
		return h.Follows.Add(follow)

	default:
		add := services.NewSocialgraphFollowRequest().Add
		add.Source, add.Target, add.Viewer = follower, person, viewer
		err := h.FollowEdges.Add(add)
		if an_handlers.IsRulesNotAgreed(err) {
			// A group here with rules, which nobody elsewhere can agree to
			// here: asked, and its admins answer, as they read the rules
			// for them (roadmap row 73). Their server is told when they do
			// (requestAnswered).
			add.IsFollowRequest = true
			if err := h.FollowEdges.Add(add); err != nil {
				return err
			}
			follow.State = repositories.FollowPending
			return h.Follows.Add(follow)
		}
		if err != nil {
			return err
		}
	}

	if err := h.Follows.Add(follow); err != nil {
		return err
	}
	return h.send(ctx, person.ID, from.Inbox,
		ap.NewAccept(h.addresses.Activity(newUUID()), actor, from.ID, activity.ID), "accept:"+activity.ID)
}

// answered is somebody elsewhere saying yes or no to a follow that
// somebody here asked for.
//
// It is matched to a follow this installation is waiting on: from the
// person who signed, of somebody here, and by what the follow was called
// when it was sent. An answer to a question nobody asked does nothing, so
// nobody can be made to follow somebody by being told they were accepted.
func (h *Handlers) answered(from *remote.Actor, activity *ap.Activity, yes bool) error {
	kept, err := h.Actors.ReadByURI(from.ID)
	if err != nil || kept == nil {
		return err
	}

	// What was answered: the Follow quoted whole, or only its address.
	followID := activity.ObjectID()
	var localUUID string
	if inner := activity.Inner(); inner != nil {
		if inner.Type != "" && inner.Type != "Follow" {
			return nil
		}
		localUUID = h.addresses.UUIDOf(inner.ActorID())
	}

	var follow *repositories.Follow
	if person := h.personByUUID(localUUID); person != nil {
		follow, err = h.Follows.Read(person.ID, kept.NodeID, repositories.FollowOut)
	} else if followID != "" {
		follow, err = h.Follows.ReadByActivity(followID)
	}
	if err != nil || follow == nil || follow.Direction != repositories.FollowOut || follow.RemoteID != kept.NodeID {
		return err
	}
	if followID != "" && followID != follow.ActivityID {
		return nil
	}

	follower, err := h.Nodes.Read(follow.LocalID)
	if err != nil || follower == nil {
		return err
	}
	followed, err := h.Nodes.Read(follow.RemoteID)
	if err != nil || followed == nil {
		return err
	}
	// Whether it was asked, not followed: somebody who approves their
	// followers (roadmap row 130). Their answer settles the request here.
	asked := false
	if relation, err := h.Relations.Read(followed.ID, follower.ID); err == nil && relation != nil {
		asked = relation.HasRequested
	}

	if yes {
		follow.State = repositories.FollowAccepted
		if err := h.Follows.Add(follow); err != nil || !asked {
			return err
		}
		// Accepted first, so that the request's going is not taken for its
		// being taken back and answered with an Undo (localUnasked). The
		// graph's accept makes the follow, counts it, and tells whoever
		// asked.
		viewer := entities.NewViewer()
		viewer.ID = followed.ID
		accept := services.NewSocialgraphFollowRequest().Edit
		accept.Source, accept.Target, accept.Viewer = follower, followed, viewer
		accept.AcceptFollowRequest = true
		if err := h.FollowEdges.Edit(accept); err != nil {
			return err
		}
		// What they posted lately, now that it may be seen. Not waited for.
		if kept, err := h.Actors.ReadByNode(followed.ID); err == nil && kept != nil {
			h.later(func() { h.backfill(kept) })
		}
		return nil
	}

	// Told no, or dropped later: the follow, or the request, is taken away.
	// Forgotten first, so that the follow's going is not taken for the
	// person here unfollowing, and answered with an Undo.
	if err := h.Follows.Delete(follow.LocalID, follow.RemoteID, repositories.FollowOut); err != nil {
		return err
	}
	viewer := entities.NewViewer()
	viewer.ID = follower.ID
	remove := services.NewSocialgraphFollowRequest().Delete
	remove.Source, remove.Target, remove.Viewer = follower, followed, viewer
	remove.IsFollowRequest = asked
	if err := h.FollowEdges.Delete(remove); err != nil {
		return err
	}
	// Told no before they ever said yes: whoever followed is told, or they
	// would go on thinking they follow. A follower dropped later is not.
	if follow.State != repositories.FollowAccepted {
		h.announceDeclined(follower, followed)
	}
	return nil
}

// announceDeclined says that a profile elsewhere said no to somebody here,
// for notification-service to tell them. Not waited for, and not tried
// again.
func (h *Handlers) announceDeclined(follower, followed *entities.AnahitaNode) {
	if h.Announce == nil {
		return
	}
	name := fmt.Sprintf(event.EventFormatEdgeFollowRequestDeclined, "activitypub-service")
	payload := &event.EventPayload{
		Name:          name,
		SourceService: "activitypub-service",
		ObjectID:      follower.ID,
		ObjectType:    follower.Type,
		TargetID:      followed.ID,
		TargetType:    followed.Type,
		ViewerID:      follower.ID,
	}
	h.later(func() {
		if err := h.Announce(payload, name); err != nil {
			log.Printf("saying that %d declined %d: %v", followed.ID, follower.ID, err)
		}
	})
}

// The longest post that is kept. Longer ones are cut, and can be read whole
// where they were written.
const receivedNoteMax = 20000

// received is somebody elsewhere having posted, or changed a post.
//
// A post is kept only when somebody here follows whoever wrote it: this
// installation is not a copy of the fediverse, and what nobody here asked
// for is not stored. And only when it is the sender's own, open to
// everybody. A reply is kept by rules of its own: see receivedReply.
func (h *Handlers) received(ctx context.Context, from *remote.Actor, activity *ap.Activity) error {
	note := activity.Note()
	if note == nil {
		return nil
	}
	// For people alone: a message (messages.go).
	if handled, err := h.receivedMessage(ctx, from, note, activity); handled || err != nil {
		return err
	}
	if note.IsReply() {
		return h.receivedReply(ctx, from, note, activity)
	}

	kept, err := h.Actors.ReadByURI(from.ID)
	if err != nil || kept == nil {
		return err
	}
	// In a group here, which repeats it (roadmap row 73, phase 4).
	if handled, err := h.receivedInGroupHere(ctx, kept, activity, note); handled || err != nil {
		return err
	}
	return h.keepNote(kept, note)
}

// keepable says whether a post of somebody elsewhere is one that may be
// kept at all: a note, or a page or an article, which are posts in a group
// (groupPost); theirs, at an address on their own server; public, and not a
// reply; and not the post that tells of a collection (decision 55), which is
// kept as the collection.
func (h *Handlers) keepable(author *repositories.RemoteActor, note *ap.ReceivedNote) bool {
	if note == nil || !groupPost(note.Type) || note.Author() != author.URI {
		return false
	}
	if !sameHost(note.ID, author.URI) || h.Site.IsOurs(note.ID) || len(note.ID) > 512 {
		return false
	}
	return note.IsPublic() && !note.IsReply() && note.AnnouncedCollection() == ""
}

// keepNote keeps one post of somebody elsewhere, if it is one that is kept.
// The same rule whether it was sent here or read from the list of what they
// have posted.
func (h *Handlers) keepNote(author *repositories.RemoteActor, note *ap.ReceivedNote) error {
	// A Page or an Article only as a post in a group, below.
	if !h.keepable(author, note) {
		return nil
	}

	// A post a group repeated is kept on the group: its author's own copy
	// of it, changed, changes it there (roadmap row 73). Only the group's
	// repeat puts a post in a group; naming the group does not.
	if group := h.groupKeeping(note.ID, author.NodeID); group > 0 {
		return h.storeAs(group, author.NodeID, note, 0)
	}
	if note.Type != "Note" {
		return nil
	}

	followed, err := h.Follows.IsFollowedFromHere(author.NodeID)
	if err != nil || !followed {
		return err
	}

	return h.store(author.NodeID, note, 0)
}

// store keeps a note that has been found to be one that is kept: on its
// author's profile, and under what it answers when it answers something.
func (h *Handlers) store(authorID int64, note *ap.ReceivedNote, parentID int64) error {
	return h.storeAs(authorID, authorID, note, parentID)
}

// storeAs is store for a post whose owner is not its author: a post in a
// group of another server, owned by the group and written by createdBy
// (roadmap row 73). A post of a person is owned by them and written by them.
func (h *Handlers) storeAs(ownerID, createdBy int64, note *ap.ReceivedNote, parentID int64) error {
	authorID := createdBy
	// With pictures it is a photo post, which is what a post with pictures
	// is here. What it was first kept as it stays, whatever came after.
	pictures := h.picturesToKeep(note)
	// A video or a sound: its picture is the post's when it has none of its
	// own, and the file is copied here when first played (roadmap row 120).
	media := note.Media()
	if media != nil && len(pictures) == 0 && media.Poster() != "" && h.keeper().CanKeepPictures() {
		pictures = []federation.Picture{{URL: media.Poster(), Alt: media.Name}}
	}
	kind := constants.NodeMediumNoteEntityType
	if known, err := h.Nodes.ReadByURI(note.ID); err == nil && known != nil && known.ID != 0 {
		kind = known.Type
	} else if len(pictures) > 0 {
		kind = constants.NodeMediumPhotoEntityType
	}

	node := entities.NewAnahitaNode()
	node.Type = kind
	node.URI = note.ID
	node.OriginDomain = hostOf(note.ID)
	node.OwnerID = ownerID
	node.CreatedBy = createdBy
	node.ParentID = parentID
	// A quote, kept as one when its author let it be (roadmap row 156):
	// then the line that leads to the quoted post goes, as it shows.
	content := pageContent(note)
	if parentID == 0 {
		if node.QuoteID = h.keepsQuote(note); node.QuoteID > 0 {
			content = withoutQuoteLine(content)
		}
	}
	words := federation.CutRunes(h.namedHere(federation.WithoutCustomEmoji(federation.PostToMarkdown(content), note.Tag)), receivedNoteMax)
	node.Body = words
	// A video or a sound is not kept: the post leads to where it is. Not
	// a link for a card, which would say its words again.
	if note.HasVideo() {
		node.Body = federation.WithVideoLink(words, note.Page(), hostOf(note.ID))
	}
	node.Language = note.Language()
	// Addressed to everybody only in `cc`: left out of where posts are
	// found, as its author asked (roadmap row 229).
	node.Unlisted = note.IsUnlisted()
	// Its content warning, with its pictures and its media kept behind it.
	node.Warning, node.WarningText = note.Warning()
	// Who may quote it, as its author says, followed when they change it
	// (roadmap row 162).
	node.QuotePolicy = note.QuotePolicy()
	if published, err := time.Parse(time.RFC3339, note.Published); err == nil {
		node.CreatedAt = published
	}
	if node.Body == "" && kind != constants.NodeMediumPhotoEntityType {
		// Nothing to show: no words, no video to lead to, and no picture
		// that is kept.
		return nil
	}
	var elsewhere *videos.Elsewhere
	if media != nil {
		elsewhere = &videos.Elsewhere{
			Kind:   videos.ElsewhereVideo,
			Source: media.URL,
			Page:   note.Page(),
			Site:   hostOf(note.ID),
			Type:   media.MediaType,
		}
		if media.IsAudio() {
			elsewhere.Kind = videos.ElsewhereAudio
		} else {
			// Its captions or subtitles, as an Anahita server or PeerTube
			// sends them, fetched with it when it is copied here (roadmap
			// row 231).
			elsewhere.Captions = note.Captions()
		}
		node.Meta = videos.WithElsewhere(nil, elsewhere)
	}

	saved, created, err := h.Nodes.AddRemote(node)
	if status.Code(err) == codes.InvalidArgument {
		// Refused by the graph as something it cannot be: a post kept
		// already on another profile (a post its author sent here before
		// its group repeated it, or the other way round), or one whose
		// owner or author is not one it takes. Sending it again would not
		// change that, so the sender is not asked to (roadmap row 73).
		log.Printf("%s is not kept: %v", note.ID, err)
		return nil
	}
	if err != nil {
		return err
	}
	h.announceKept(saved, authorID, created)

	// The places it names, matched to locations here or made, as it is
	// now: a later edit there takes off what it no longer names. After the
	// server that sent it is answered, as its pictures are.
	if saved != nil && h.Tags != nil && h.TakesLocations {
		h.later(func() { h.locate(saved, note, authorID) })
	}

	// The card of the link in it, read by this installation itself. After
	// the server that sent it is answered, as its pictures are: reading
	// another site's page can take seconds (roadmap row 170).
	if saved != nil && h.Cards != nil && federation.CardLink(words) != "" {
		h.later(func() { h.addCard(saved, node, words, elsewhere) })
	}

	// Its pictures are fetched after it is kept, and not waited for: the
	// server that sent it is answered now, and a picture takes a while.
	if saved != nil && saved.Type == constants.NodeMediumPhotoEntityType && len(pictures) > 0 {
		h.later(func() { h.copyPostPictures(saved, pictures) })
	}
	return nil
}

// isPost says whether something is a post other servers can be spoken to
// about: a note, a photo post or a video post, which between servers are a
// note with pictures or with a video, and an article, which is an Article.
// Topics stay here. Video posts were left out of this
// when they began to go out, so a reply under one, a repost of one and a
// reply to one from elsewhere were all refused.
func isPost(node *entities.AnahitaNode) bool {
	if node == nil {
		return false
	}
	return node.Type == constants.NodeMediumNoteEntityType ||
		node.Type == constants.NodeMediumPhotoEntityType ||
		videos.IsOurs(node.Type) ||
		node.Type == constants.NodeMediumArticleEntityType
}

// announceKept says that a post from another server was kept or changed,
// so that it is given its hashtags: the ones it names are made if they are
// not there, as for a post written here, and it is found under them.
//
// Not waited for, and not tried again: a post whose hashtags were missed
// is still kept and shown, and is given them the next time it changes.
func (h *Handlers) announceKept(note *entities.AnahitaNode, authorID int64, created bool) {
	if h.Announce == nil || note == nil || note.ID == 0 || authorID == 0 {
		return
	}

	name := event.RemoteNoteEvent(created)
	payload := &event.EventPayload{
		Name:          name,
		SourceService: "activitypub-service",
		OwnerID:       authorID,
		OwnerType:     constants.NodeActorActivityPubPersonEntityType,
		SubjectID:     authorID,
		SubjectType:   constants.NodeActorActivityPubPersonEntityType,
		ObjectID:      note.ID,
		ObjectType:    note.Type,
		// Whoever wrote it is who a hashtag it is the first to use is
		// put down to.
		ViewerID: authorID,
	}

	h.later(func() {
		if err := h.Announce(payload, name); err != nil {
			log.Printf("saying that %s was kept: %v", note.URI, err)
		}
	})
}

// withdrawn is somebody elsewhere having taken a post away.
func (h *Handlers) withdrawn(from *remote.Actor, activity *ap.Activity) error {
	gone := activity.ObjectID()
	if gone == "" || !sameHost(gone, from.ID) {
		return nil
	}

	kept, err := h.Actors.ReadByURI(from.ID)
	if err != nil || kept == nil {
		return err
	}

	// Themselves: their account was closed there. They go from here, with
	// what they posted and everybody's follows of them and theirs of
	// everybody.
	if gone == from.ID {
		return h.forget(kept)
	}
	// A message of theirs (messages.go).
	if handled, err := h.messageWithdrawn(context.Background(), kept, gone); handled || err != nil {
		return err
	}
	// An event of theirs (events_in.go).
	if handled, err := h.eventWithdrawn(kept, gone); handled || err != nil {
		return err
	}
	// A post of theirs that a group here repeated: the group repeats its
	// going too (roadmap row 73, phase 4).
	was, _ := h.Nodes.ReadByURI(gone)
	if err := h.takeDown(kept, gone); err != nil {
		return err
	}
	if was == nil || was.ID == 0 || was.CreatedBy != kept.NodeID {
		return nil
	}
	return h.groupHereRepeatsGone(context.Background(), was.ID, activity.Raw, "delete:"+activity.ID)
}

// takeDown removes a post that somebody kept here owned, and says so to
// whoever was told of it. The graph takes it away only in its owner's name:
// a person's post, or a group's, which the group takes down when it repeats
// a deletion (roadmap row 73). A post in a group also goes when its author
// takes it back, as the group's server may not repeat that.
func (h *Handlers) takeDown(kept *repositories.RemoteActor, gone string) error {
	// What it was here, to say afterwards that it is gone, and what
	// pictures of it are in storage.
	was, _ := h.Nodes.ReadByURI(gone)
	var pictures []*entities.PhotoFile
	if was != nil && was.Type == constants.NodeMediumPhotoEntityType && h.PhotoFiles != nil {
		pictures, _ = h.PhotoFiles.BrowsePhotoFiles([]int64{was.ID})
	}

	owner, ownerType := kept.NodeID, constants.NodeActorActivityPubPersonEntityType
	// Who takes it down: its author, or its group.
	subjectType := constants.NodeActorActivityPubPersonEntityType
	if was != nil && was.OwnerType == constants.NodeActorActivityPubGroupEntityType &&
		(was.OwnerID == kept.NodeID || was.CreatedBy == kept.NodeID) {
		owner, ownerType = was.OwnerID, was.OwnerType
		if was.OwnerID == kept.NodeID {
			subjectType = was.OwnerType
		}
	}
	// A post of theirs in a group here, which they take back (roadmap row
	// 73, phase 4).
	if was != nil && was.IsRemote() && was.OwnerType == constants.NodeActorGroupEntityType && was.CreatedBy == kept.NodeID {
		owner, ownerType = was.OwnerID, was.OwnerType
	}
	// A comment in a group's thread, taken down by the group, as its
	// moderators do: in its writer's name, whose it is.
	if was != nil && was.RootID > 0 && was.IsRemote() && was.OwnerID != kept.NodeID && h.groupOwnsThread(kept.NodeID, was.RootID) {
		owner, subjectType = was.OwnerID, constants.NodeActorActivityPubGroupEntityType
	}

	deleted, err := h.Nodes.DeleteRemote(gone, owner)
	if err != nil || !deleted || was == nil || was.ID == 0 {
		return err
	}
	if len(pictures) > 0 {
		h.later(func() { h.deletePostPictures(was, pictures) })
	}
	if h.Announce == nil {
		return nil
	}

	// Whoever was told of it, a reply to something of theirs, is not left
	// with news that leads nowhere.
	payload := &event.EventPayload{
		Name:          event.RemoteNoteDeleted,
		SourceService: "activitypub-service",
		OwnerID:       owner,
		OwnerType:     ownerType,
		SubjectID:     kept.NodeID,
		SubjectType:   subjectType,
		ObjectID:      was.ID,
		ObjectType:    was.Type,
		ViewerID:      kept.NodeID,
	}
	h.later(func() {
		if err := h.Announce(payload, event.RemoteNoteDeleted); err != nil {
			log.Printf("saying that %s is gone: %v", gone, err)
		}
	})
	return nil
}

// forget removes somebody from another server and everything of theirs.
func (h *Handlers) forget(kept *repositories.RemoteActor) error {
	// What this service keeps goes first, so that the follows' going is not
	// taken for somebody here unfollowing, and answered with an Undo.
	if err := h.Follows.DeleteAllWith(kept.NodeID); err != nil {
		return err
	}
	// Their picture, which is in this installation's storage.
	if node, err := h.Nodes.Read(kept.NodeID); err == nil {
		h.deleteAvatar(node)
	}
	// Their photo posts, with their pictures in storage, which the graph's
	// removal of them would leave.
	h.removePhotoPosts(kept.NodeID)
	if _, err := h.Nodes.DeleteRemoteActor(kept.URI); err != nil {
		return err
	}
	if err := h.Actors.Delete(kept.NodeID); err != nil {
		return err
	}
	// The other services are told, as of a purge: the reports about them
	// are closed, and what was chosen about them goes.
	h.announceGone(kept.NodeID)
	return nil
}

// refreshed is somebody elsewhere having changed their profile. What they
// sent is not taken at its word: they are read again from their own server,
// and believed as far as anybody is.
func (h *Handlers) refreshed(ctx context.Context, from *remote.Actor) error {
	_, err := h.refreshedActor(ctx, from)
	return err
}

// refreshedActor is refreshed, saying what their server said of them; nil
// when nobody is kept for them here.
func (h *Handlers) refreshedActor(ctx context.Context, from *remote.Actor) (*remote.Actor, error) {
	kept, err := h.Actors.ReadByURI(from.ID)
	if err != nil || kept == nil {
		// Nobody kept here: nothing to bring up to date.
		return nil, err
	}
	fetched, err := remote.Fetch(ctx, h.Fetcher, from.ID, h.Site.IsOurs)
	if err != nil {
		return nil, err
	}
	_, err = h.keep(fetched)
	return fetched, err
}

func hostOf(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Host)
}

func sameHost(a, b string) bool {
	host := hostOf(a)
	return host != "" && host == hostOf(b)
}

// unfollowed is somebody elsewhere taking a follow back, or a request to.
func (h *Handlers) unfollowed(from *remote.Actor, follow *ap.Activity) error {
	// Whose follow it is, is whoever signed: an Undo of somebody else's
	// follow undoes nothing.
	if follow.ActorID() != "" && follow.ActorID() != from.ID {
		return nil
	}

	// Somebody here, whether or not they are still on the fediverse: a
	// follow may always be taken back.
	person := h.personByUUID(h.addresses.UUIDOf(follow.ObjectID()))
	if person == nil || person.IsRemote() {
		return nil
	}

	kept, err := h.Actors.ReadByURI(from.ID)
	if err != nil || kept == nil {
		return err
	}
	follower, err := h.Nodes.Read(kept.NodeID)
	if err != nil || follower == nil || follower.ID == 0 {
		return err
	}

	viewer := entities.NewViewer()
	viewer.ID = follower.ID

	// What was kept of the follow goes first: the edge's going is heard on
	// the bus, and with nothing kept it is not taken for the person here
	// removing their follower, who would send a Reject (followerRemoved).
	if err := h.Follows.Delete(person.ID, follower.ID, repositories.FollowIn); err != nil {
		return err
	}

	// The follow, and the request to, whichever there is.
	for _, request := range []bool{false, true} {
		remove := services.NewSocialgraphFollowRequest().Delete
		remove.Source, remove.Target, remove.Viewer, remove.IsFollowRequest = follower, person, viewer, request
		if err := h.FollowEdges.Delete(remove); err != nil {
			return err
		}
	}

	return nil
}

// known is the node kept for somebody elsewhere, made now if this is the
// first that is heard of them.
func (h *Handlers) known(ctx context.Context, from *remote.Actor) (*entities.AnahitaNode, error) {
	if kept, err := h.Actors.ReadByURI(from.ID); err == nil && kept != nil {
		if node, err := h.Nodes.Read(kept.NodeID); err == nil && node != nil && node.ID != 0 {
			return node, nil
		}
	}

	// Checked against a kept key, there is no description to keep them by:
	// it is read now.
	if from.Username == "" {
		fetched, err := remote.Fetch(ctx, h.Fetcher, from.ID, h.Site.IsOurs)
		if err != nil {
			return nil, err
		}
		from = fetched
	}
	return h.keep(from)
}
