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

	"github.com/labstack/echo/v4"
)

const (
	groupID    = 970
	groupUUID  = "b7e2d4a1-3c5f-4e8a-9d0b-6f1a2c3e4d5f"
	groupActor = "https://api.example.org/ap/users/" + groupUUID
)

// A group here, off the fediverse until its administrators put it on
// (roadmap row 73). Its administrator is Ana.
func groupWorld() *inboxWorld {
	w := newInboxWorld()

	group := entities.NewAnahitaNode()
	group.ID, group.UUID, group.Alias, group.Name = groupID, groupUUID, "bridge-crew", "Bridge crew"
	group.Type = constants.NodeActorGroupEntityType
	group.Access, group.Enabled = "public", true

	w.nodes.people = append(w.nodes.people, group)
	w.accounts.enabled[groupID] = false
	return w
}

// A group is off the fediverse until one of its administrators puts it on,
// and they take it off again, as a channel's are. Anybody else may not.
func TestAGroupHereIsOnTheFediverseWhenItsAdministratorsSaySo(t *testing.T) {
	w := groupWorld()
	w.relations.relation = &entities.ActorRelation{ActorAId: groupID, ActorBId: anaID, HasAdmin: true}

	call := func(handler echo.HandlerFunc, method string, viewer int64, body string) (*httptest.ResponseRecorder, Settings) {
		ec := echo.New()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/activitypub/settings?person_id=970", strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		c := ec.NewContext(req, rec)
		v := entities.NewViewer()
		v.ID, v.PersonType = viewer, "registered"
		c.Set(constants.ViewerContextKey, v)
		_ = handler(c)
		var settings Settings
		_ = json.Unmarshal(rec.Body.Bytes(), &settings)
		return rec, settings
	}

	if rec := w.get(w.h.Actor, "/ap/users/"+groupUUID, "uuid", groupUUID); rec.Code != http.StatusNotFound {
		t.Fatalf("a group before it is put on: %d", rec.Code)
	}

	rec, settings := call(w.h.ReadSettings, http.MethodGet, anaID, "")
	if rec.Code != http.StatusOK || settings.Enabled || !settings.Available || settings.Handle != "bridge-crew@example.org" {
		t.Errorf("off until chosen: %d %+v", rec.Code, settings)
	}

	rec, settings = call(w.h.EditSettings, http.MethodPut, anaID, `{"enabled":true}`)
	if rec.Code != http.StatusOK || !settings.Enabled || !w.accounts.enabled[groupID] {
		t.Fatalf("put on by its administrator: %d %+v", rec.Code, settings)
	}

	rec = w.get(w.h.WebFinger, "/.well-known/webfinger?resource=acct:bridge-crew@example.org")
	var jrd ap.JRD
	_ = json.Unmarshal(rec.Body.Bytes(), &jrd)
	if rec.Code != http.StatusOK || len(jrd.Links) == 0 || jrd.Links[0].Href != groupActor {
		t.Fatalf("WebFinger: %d %+v", rec.Code, jrd)
	}

	rec = w.get(w.h.Actor, "/ap/users/"+groupUUID, "uuid", groupUUID)
	var actor map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &actor)
	if rec.Code != http.StatusOK || actor["type"] != "Group" || actor["preferredUsername"] != "bridge-crew" || actor["manuallyApprovesFollowers"] != true {
		t.Errorf("the actor: %d %v", rec.Code, actor)
	}

	// Somebody who administers nothing of it may not change it, nor read
	// its settings.
	w.relations.relation = &entities.ActorRelation{ActorAId: groupID, ActorBId: 99}
	if rec, _ := call(w.h.ReadSettings, http.MethodGet, 99, ""); rec.Code != http.StatusForbidden {
		t.Errorf("somebody else reading: %d", rec.Code)
	}
	if rec, _ := call(w.h.EditSettings, http.MethodPut, 99, `{"enabled":false}`); rec.Code != http.StatusForbidden || !w.accounts.enabled[groupID] {
		t.Errorf("somebody else taking it off: %d", rec.Code)
	}
}

// A follow of a group is a request: the group has rules, so it is neither
// followed nor accepted until its administrators answer it.
func TestAFollowOfAGroupIsARequestNotAFollow(t *testing.T) {
	w := groupWorld()
	w.accounts.enabled[groupID] = true

	body := `{"id":"` + followID + `","type":"Follow","actor":"` + aliceID + `","object":"` + groupActor + `"}`
	if rec := w.fromAlice(body); rec.Code != http.StatusAccepted {
		t.Fatalf("%d", rec.Code)
	}

	if len(w.edges.log) != 1 || w.edges.log[0] != "add request alice@mastodon.example>bridge-crew" {
		t.Errorf("edges %v", w.edges.log)
	}
	if len(w.queue.sent) != 0 {
		t.Errorf("a request was accepted: %+v", w.queue.sent)
	}
	var saved *repositories.Follow
	for _, f := range w.follows.kept {
		saved = f
	}
	if saved == nil || saved.LocalID != groupID || saved.State != repositories.FollowPending {
		t.Errorf("recorded %+v", saved)
	}
}
