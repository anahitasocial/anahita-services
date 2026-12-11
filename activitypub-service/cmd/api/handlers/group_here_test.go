package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
