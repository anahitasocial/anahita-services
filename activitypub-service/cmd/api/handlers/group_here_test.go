package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"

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
	// Its follows are requests here, which the profile does not say.
	if rec.Code != http.StatusOK || actor["type"] != "Group" || actor["preferredUsername"] != "bridge-crew" || actor["manuallyApprovesFollowers"] != false {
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

// What a group here has announced: by the post's id, and the group.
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
	if _, ok := f.kept[nodeID]; !ok {
		return false, nil
	}
	delete(f.kept, nodeID)
	return true, nil
}

// A post made by somebody here, in a group here, goes out as their Create,
// and the group announces it to its followers, once. Deleting it sends the
// Delete and takes the announcement back.
func TestAPostInAGroupHereIsAnnouncedByTheGroup(t *testing.T) {
	w := groupWorld()
	w.accounts.enabled[groupID] = true
	w.relations.relation = nil
	w.h.GroupAnnounces = &fakeGroupAnnounces{kept: map[int64]int64{}}
	w.follows.inboxes = []string{"https://mastodon.example/inbox"}

	note := anasNote()
	note.OwnerID, note.OwnerType = groupID, constants.NodeActorGroupEntityType
	w.nodes.people = append(w.nodes.people, note)

	_ = w.h.HandleEvent(made(noteID))
	if len(w.queue.sent) != 2 {
		t.Fatalf("queued %d: %+v", len(w.queue.sent), w.queue.sent)
	}
	create, announce := w.queue.sent[0], w.queue.sent[1]
	object, _ := create.payload["object"].(map[string]any)
	if create.actorID != anaID || create.payload["type"] != "Create" || object["audience"] != groupActor {
		t.Errorf("the post: sent as %d, %v, object %v", create.actorID, create.payload["type"], object)
	}
	if announce.actorID != groupID || announce.payload["type"] != "Announce" || announce.payload["actor"] != groupActor ||
		announce.payload["object"] != w.h.addresses.Note(noteUUID) {
		t.Errorf("the announcement: sent as %d, %+v", announce.actorID, announce.payload)
	}

	// Made once: hearing of it again sends nothing more.
	w.queue.sent = nil
	_ = w.h.HandleEvent(made(noteID))
	if len(w.queue.sent) != 0 {
		t.Errorf("announced twice: %+v", w.queue.sent)
	}

	// Deleted: the Delete goes as the author's, and the group takes back
	// its announcement.
	now := time.Now()
	note.DeletedAt = &now
	_ = w.h.HandleEvent(deleted(noteID))
	if len(w.queue.sent) != 2 {
		t.Fatalf("on deletion, queued %d: %+v", len(w.queue.sent), w.queue.sent)
	}
	// The group's undo is sent first: the author's Delete follows it.
	undo, del := w.queue.sent[0], w.queue.sent[1]
	if del.actorID != anaID || del.payload["type"] != "Delete" {
		t.Errorf("the deletion: sent as %d, %+v", del.actorID, del.payload)
	}
	inner, _ := undo.payload["object"].(map[string]any)
	if undo.actorID != groupID || undo.payload["type"] != "Undo" || inner["type"] != "Announce" || undo.payload["actor"] != groupActor {
		t.Errorf("the undo: sent as %d, %+v", undo.actorID, undo.payload)
	}
	if left, _ := w.h.GroupAnnounces.Read(noteID); left != nil {
		t.Errorf("the announcement is still kept: %+v", left)
	}
}

// The admins of a group, as the graph names them.
type fakeAdmins struct {
	services.ActorAdminsGRPCInterface
	admins []*entities.AnahitaNode
}

func (f *fakeAdmins) Browse(int64) ([]*entities.AnahitaNode, error) { return f.admins, nil }

// A group's moderators are its admins who are on the fediverse, and nobody
// who is not. Its actor says whether only they post, and lists them.
func TestAGroupsModeratorsAreItsAdminsOnTheFediverse(t *testing.T) {
	w := groupWorld()
	w.accounts.enabled[groupID] = true

	// Ana is on the fediverse; Worf, an admin too, is not.
	const worfID, worfUUID = 972, "3f9a8b7c-6d5e-4f30-9a2b-1c0d9e8f7a6b"
	worf := entities.NewAnahitaNode()
	worf.ID, worf.UUID, worf.Alias, worf.Name = worfID, worfUUID, "worf", "Worf"
	worf.Type, worf.Access, worf.Enabled = constants.NodeActorPersonEntityType, "public", true
	w.nodes.people = append(w.nodes.people, worf)
	w.accounts.enabled[worfID] = false

	w.h.Admins = &fakeAdmins{admins: []*entities.AnahitaNode{w.nodes.people[0], worf}}

	moderators := "https://api.example.org/ap/users/" + groupUUID + "/moderators"
	rec := w.get(w.h.Moderators, "/ap/users/"+groupUUID+"/moderators", "uuid", groupUUID)
	var listed ap.Moderators
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	if rec.Code != http.StatusOK || listed.ID != moderators || listed.TotalItems != 1 || len(listed.OrderedItems) != 1 || listed.OrderedItems[0] != anaActor {
		t.Errorf("the moderators: %d %+v", rec.Code, listed)
	}

	rec = w.get(w.h.Actor, "/ap/users/"+groupUUID, "uuid", groupUUID)
	var actor map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &actor)
	if actor["moderators"] != moderators || actor["attributedTo"] != moderators || actor["postingRestrictedToMods"] != nil {
		t.Errorf("the actor names its moderators: %v", actor)
	}

	// Only its admins may post in it when its notes are theirs alone.
	w.nodes.people[1].FeaturesRaw = json.RawMessage(`[{"service":"text-service","add_permissions":[{"entity":"note","access":"admins"}]}]`)
	rec = w.get(w.h.Actor, "/ap/users/"+groupUUID, "uuid", groupUUID)
	actor = map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &actor)
	if actor["postingRestrictedToMods"] != true {
		t.Errorf("admins only, but not said: %v", actor)
	}
}
