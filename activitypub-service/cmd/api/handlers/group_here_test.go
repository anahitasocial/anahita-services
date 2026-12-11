package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"

	"github.com/labstack/echo/v4"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	bajorID    = 970
	bajorUUID  = "8b1e2c3d-4f5a-4b6c-8d7e-9f0a1b2c3d4e"
	bajorActor = "https://api.example.org/ap/users/" + bajorUUID
	// Odo, an admin of the group who is not on the fediverse himself.
	odoID = 971
)

type fakeAdmins struct{ admins []*entities.AnahitaNode }

func (f *fakeAdmins) Browse(int64) ([]*entities.AnahitaNode, error) { return f.admins, nil }

type fakeProfiles struct{ read *entities.AnahitaNode }

func (f *fakeProfiles) ReadOfType(int64, string, *entities.Viewer) (*entities.AnahitaNode, error) {
	return f.read, nil
}

// Bajor, a group here put on the fediverse by its admins, Ana and Odo: Ana
// is on the fediverse, Odo is not.
func groupHereWorld() (*inboxWorld, *entities.AnahitaNode) {
	w := newInboxWorld()
	bajor := entities.NewAnahitaNode()
	bajor.ID, bajor.UUID, bajor.Alias, bajor.Name = bajorID, bajorUUID, "bajor", "Bajor"
	bajor.Type = constants.NodeActorGroupEntityType
	bajor.Access, bajor.Enabled = "public", true

	odo := entities.NewAnahitaNode()
	odo.ID, odo.UUID, odo.Alias = odoID, "1d2e3f4a-5b6c-4d7e-8f9a-0b1c2d3e4f5a", "odo"
	odo.Type = constants.NodeActorPersonEntityType
	odo.Access, odo.Enabled = "public", true

	w.nodes.people = append(w.nodes.people, bajor, odo)
	w.accounts.enabled[bajorID] = true
	w.h.Admins = &fakeAdmins{admins: []*entities.AnahitaNode{w.ana, odo}}
	w.h.Profiles = &fakeProfiles{read: bajor}
	return w, bajor
}

// THE RULE THIS GUARDS: a group here on the fediverse is a Group, found by
// its handle, naming as its moderators its admins who are on the fediverse
// and nobody else, and saying when only they post in it.
func TestAGroupHereIsAGroupWithItsModerators(t *testing.T) {
	w, bajor := groupHereWorld()

	rec := w.get(w.h.WebFinger, "/.well-known/webfinger?resource=acct:bajor@example.org")
	var jrd ap.JRD
	_ = json.Unmarshal(rec.Body.Bytes(), &jrd)
	if rec.Code != http.StatusOK || len(jrd.Links) == 0 || jrd.Links[0].Href != bajorActor {
		t.Fatalf("WebFinger: %d %+v", rec.Code, jrd)
	}

	rec = w.get(w.h.Actor, "/ap/users/"+bajorUUID, "uuid", bajorUUID)
	var actor map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &actor)
	if rec.Code != http.StatusOK || actor["type"] != "Group" || actor["preferredUsername"] != "bajor" ||
		actor["moderators"] != bajorActor+"/moderators" || actor["attributedTo"] != bajorActor+"/moderators" ||
		actor["postingRestrictedToMods"] != nil || actor["manuallyApprovesFollowers"] != false {
		t.Errorf("the actor: %d %v", rec.Code, actor)
	}

	rec = w.get(w.h.Moderators, "/ap/users/"+bajorUUID+"/moderators", "uuid", bajorUUID)
	var moderators ap.Members
	_ = json.Unmarshal(rec.Body.Bytes(), &moderators)
	if rec.Code != http.StatusOK || len(moderators.OrderedItems) != 1 || moderators.OrderedItems[0] != anaActor {
		t.Errorf("moderators: %d %+v; want ana alone", rec.Code, moderators)
	}
	// Ana's profile has none: it is no group.
	if rec := w.get(w.h.Moderators, "/", "uuid", anaUUID); rec.Code != http.StatusNotFound {
		t.Errorf("ana's moderators: %d", rec.Code)
	}

	// Only its admins post in it.
	restricted := *bajor
	_ = restricted.SetFeatures([]*entities.AnahitaNodeFeature{{
		Service: constants.TextService, Enabled: true,
		AddPermissions: []entities.AnahitaNodeAddPermission{{Entity: "note", Access: constants.AnahitaAccessAdmins}},
	}})
	w.h.Profiles = &fakeProfiles{read: &restricted}
	rec = w.get(w.h.Actor, "/", "uuid", bajorUUID)
	actor = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &actor)
	if actor["postingRestrictedToMods"] != true {
		t.Errorf("a group only its admins post in: %v", actor["postingRestrictedToMods"])
	}

	// Not open to everybody: not there.
	bajor.Access = "followers"
	if rec := w.get(w.h.Actor, "/", "uuid", bajorUUID); rec.Code != http.StatusNotFound {
		t.Errorf("a group for its followers: %d", rec.Code)
	}
}

func followBajor() string {
	return `{"id":"` + followID + `","type":"Follow","actor":"` + aliceID + `","object":"` + bajorActor + `"}`
}

// A group with no rules is followed from elsewhere as a person is.
func TestAGroupWithNoRulesIsFollowedAtOnce(t *testing.T) {
	w, _ := groupHereWorld()
	if rec := w.fromAlice(followBajor()); rec.Code != http.StatusAccepted {
		t.Fatalf("%d", rec.Code)
	}
	if len(w.edges.log) != 1 || w.edges.log[0] != "add follow alice@mastodon.example>bajor" {
		t.Errorf("edges %v", w.edges.log)
	}
	if len(w.queue.sent) != 1 || w.queue.sent[0].payload["type"] != "Accept" || w.queue.sent[0].actorID != bajorID {
		t.Errorf("sent %+v", w.queue.sent)
	}
}

// THE RULE THIS GUARDS: a follow from elsewhere of a group with rules waits
// for its admins, as a request; their server is told yes when they accept
// it, and no when they decline it, once each.
func TestAFollowOfAGroupWithRulesWaitsForItsAdmins(t *testing.T) {
	answered := func(name string, sourceID int64) *event.EventPayload {
		return &event.EventPayload{Name: name, ObjectID: sourceID, TargetID: bajorID}
	}
	for _, accepted := range []bool{true, false} {
		w, _ := groupHereWorld()
		w.edges.refuseFollow = status.Error(codes.FailedPrecondition, an_handlers.RulesNotAgreed)

		if rec := w.fromAlice(followBajor()); rec.Code != http.StatusAccepted {
			t.Fatalf("%d", rec.Code)
		}
		if len(w.edges.log) != 1 || w.edges.log[0] != "add request alice@mastodon.example>bajor" || len(w.queue.sent) != 0 {
			t.Fatalf("edges %v, sent %d: want a request, and nothing told yet", w.edges.log, len(w.queue.sent))
		}
		alice, _ := w.nodes.ReadByURI(aliceID)
		follow, _ := w.follows.Read(bajorID, alice.ID, repositories.FollowIn)
		if follow == nil || follow.State != repositories.FollowPending || follow.ActivityID != followID {
			t.Fatalf("recorded %+v", follow)
		}

		if accepted {
			// The graph's accept: the follow, then the request gone.
			w.relations.relation = &entities.ActorRelation{IsLeading: true}
			_ = w.h.HandleEvent(answered("edge.follow-request.socialgraph.deleted.v1", alice.ID))
			_ = w.h.HandleEvent(answered("edge.follow.socialgraph.added.v1", alice.ID))
			_ = w.h.HandleEvent(answered("edge.follow.socialgraph.added.v1", alice.ID))
		} else {
			_ = w.h.HandleEvent(answered("edge.follow-request.socialgraph.deleted.v1", alice.ID))
			_ = w.h.HandleEvent(answered("edge.follow-request.socialgraph.deleted.v1", alice.ID))
		}

		want := map[bool]string{true: "Accept", false: "Reject"}[accepted]
		if len(w.queue.sent) != 1 || w.queue.sent[0].payload["type"] != want || w.queue.sent[0].target != aliceID+"/inbox" {
			t.Errorf("accepted %v: sent %+v, want one %s", accepted, w.queue.sent, want)
			continue
		}
		object, _ := w.queue.sent[0].payload["object"].(map[string]any)
		if object["id"] != followID {
			t.Errorf("answering %v, want her Follow", object["id"])
		}
	}
}

// A group is off the fediverse until one of its admins puts it on; a site
// administrator does not choose for it.
func TestAGroupsAdminsPutItOnTheFediverse(t *testing.T) {
	w, _ := groupHereWorld()
	w.accounts.enabled[bajorID] = false
	edit := func(viewer int64, personType string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/activitypub/settings?person_id=970", strings.NewReader(`{"enabled":true}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		c := echo.New().NewContext(req, rec)
		v := entities.NewViewer()
		v.ID, v.PersonType = viewer, personType
		c.Set(constants.ViewerContextKey, v)
		_ = w.h.EditSettings(c)
		return rec.Code
	}

	w.relations.relation = &entities.ActorRelation{ActorAId: bajorID, ActorBId: 99}
	if code := edit(99, constants.PersonTypeSuperAdmin); code != http.StatusForbidden || w.accounts.enabled[bajorID] {
		t.Errorf("a site administrator choosing for it: %d", code)
	}
	w.relations.relation = &entities.ActorRelation{ActorAId: bajorID, ActorBId: anaID, HasAdmin: true}
	if code := edit(anaID, "registered"); code != http.StatusOK || !w.accounts.enabled[bajorID] {
		t.Errorf("put on by its admin: %d", code)
	}
}

type fakeGroupAnnounces struct{ kept map[int64]int64 }

func (f *fakeGroupAnnounces) Begin(nodeID, groupID int64) (bool, error) {
	if _, ok := f.kept[nodeID]; ok {
		return false, nil
	}
	f.kept[nodeID] = groupID
	return true, nil
}

func (f *fakeGroupAnnounces) Read(nodeID int64) (*repositories.GroupAnnounce, error) {
	groupID, ok := f.kept[nodeID]
	if !ok {
		return nil, nil
	}
	return &repositories.GroupAnnounce{NodeID: nodeID, GroupID: groupID}, nil
}

func (f *fakeGroupAnnounces) End(nodeID int64) (bool, error) {
	_, ok := f.kept[nodeID]
	delete(f.kept, nodeID)
	return ok, nil
}

const lemmyInbox = "https://lemmy.example/inbox"

// Ana's note, posted in Bajor: the group's, written by her. Her followers
// are on mastodon.example; Bajor's on lemmy.example and mastodon.example.
func anasNoteInBajor() (*inboxWorld, *fakeGroupAnnounces) {
	w, bajor := groupHereWorld()
	note := anasNote()
	note.OwnerID, note.OwnerType = bajor.ID, bajor.Type
	w.nodes.people = append(w.nodes.people, note)
	w.follows.inboxes = []string{"https://mastodon.example/inbox"}
	w.follows.byActor = map[int64][]string{bajorID: {lemmyInbox, "https://mastodon.example/inbox"}}
	announces := &fakeGroupAnnounces{kept: map[int64]int64{}}
	w.h.GroupAnnounces = announces
	return w, announces
}

// repeated is what the group sent, by the type of the activity inside each
// of its Announces, and where to.
func repeated(t *testing.T, sent []queued) map[string][]string {
	t.Helper()
	by := map[string][]string{}
	for _, each := range sent {
		if each.actorID != bajorID {
			continue
		}
		inner, _ := each.payload["object"].(map[string]any)
		if each.payload["type"] != "Announce" || each.payload["actor"] != bajorActor || inner == nil {
			t.Errorf("the group sent %v", each.payload)
			continue
		}
		by[inner["type"].(string)] = append(by[inner["type"].(string)], each.target)
	}
	return by
}

// THE RULE THIS GUARDS: a post in a group here on the fediverse goes out as
// its author's Create, to their followers, naming the group as its
// audience; and the group repeats that Create, and later its Update and its
// Delete, to the group's followers (FEP-1b12).
func TestAPostInAGroupHereIsRepeatedByTheGroup(t *testing.T) {
	w, announces := anasNoteInBajor()

	for i := 0; i < 2; i++ {
		if err := w.h.HandleEvent(made(noteID)); err != nil {
			t.Fatal(err)
		}
	}
	var create map[string]any
	for _, each := range w.queue.sent {
		if each.actorID == anaID {
			if create != nil || each.target != "https://mastodon.example/inbox" {
				t.Errorf("ana's Create went to %s", targets(w.queue.sent))
			}
			create = each.payload
		}
	}
	object, _ := create["object"].(map[string]any)
	if create["type"] != "Create" || object["audience"] != bajorActor || !slices.Contains(addressed(object, "to"), bajorActor) {
		t.Fatalf("ana's Create: %v", create)
	}
	if tags, _ := json.Marshal(object["tag"]); !strings.Contains(string(tags), `"href":"`+bajorActor+`","name":"@bajor@example.org","type":"Mention"`) {
		t.Errorf("the group is not named: %s", tags)
	}
	if got := repeated(t, w.queue.sent); strings.Join(got["Create"], " ") != lemmyInbox+" https://mastodon.example/inbox" || len(got) != 1 {
		t.Errorf("the group repeated %v", got)
	}
	if announces.kept[noteID] != bajorID {
		t.Errorf("which group repeated it is not kept: %v", announces.kept)
	}

	// Changed: the group repeats the Update.
	w.queue.sent = nil
	w.note().Body = "The peas are up."
	w.note().UpdatedAt = w.note().CreatedAt.Add(time.Hour)
	if err := w.h.HandleEvent(changed(noteID)); err != nil {
		t.Fatal(err)
	}
	if got := repeated(t, w.queue.sent); len(got["Update"]) != 2 || len(got) != 1 {
		t.Errorf("the change was repeated as %v", got)
	}

	// Deleted: the group repeats the Delete, and forgets it.
	w.queue.sent = nil
	w.note().Enabled = false
	if err := w.h.HandleEvent(deleted(noteID)); err != nil {
		t.Fatal(err)
	}
	if got := repeated(t, w.queue.sent); len(got["Delete"]) != 2 || len(got) != 1 {
		t.Errorf("the deletion was repeated as %v", got)
	}
	if _, kept := announces.kept[noteID]; kept {
		t.Error("still kept as repeated")
	}
}

// A reply in a thread of a group here is repeated by the group too, as
// Lemmy's comments are.
func TestAReplyInAGroupHereIsRepeatedByTheGroup(t *testing.T) {
	w, _ := anasNoteInBajor()
	_ = w.h.HandleEvent(made(noteID))
	w.nodes.people = append(w.nodes.people, anasReply(noteID, noteID))
	w.queue.sent = nil

	if err := w.h.HandleEvent(made(replyID)); err != nil {
		t.Fatal(err)
	}
	got := repeated(t, w.queue.sent)
	if len(got["Create"]) != 2 {
		t.Fatalf("the reply was repeated as %v", got)
	}
	for _, each := range w.queue.sent {
		if each.actorID == anaID {
			object, _ := each.payload["object"].(map[string]any)
			if object["audience"] != bajorActor || !slices.Contains(addressed(object, "cc"), bajorActor) {
				t.Errorf("the reply's audience %v, cc %v", object["audience"], object["cc"])
			}
		}
	}
}

// A group here that is not on the fediverse, or not open to everybody,
// sends nothing of what is posted in it, and neither do its authors.
func TestAPostInAGroupNotOnTheFediverseStaysHere(t *testing.T) {
	for name, change := range map[string]func(w *inboxWorld){
		"turned off": func(w *inboxWorld) { w.accounts.enabled[bajorID] = false },
		"for its followers": func(w *inboxWorld) {
			for _, node := range w.nodes.people {
				if node.ID == bajorID {
					node.Access = "followers"
				}
			}
		},
	} {
		w, _ := anasNoteInBajor()
		change(w)
		_ = w.h.HandleEvent(made(noteID))
		if len(w.queue.sent) != 0 {
			t.Errorf("%s: sent to %s", name, targets(w.queue.sent))
		}
	}
}
