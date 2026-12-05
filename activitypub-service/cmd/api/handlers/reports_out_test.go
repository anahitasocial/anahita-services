package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"activitypub/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/servicecalls"
)

// Amos, kept here from another server, and a post of his.
func reportWorld() *inboxWorld {
	w := newInboxWorld()
	amos := entities.NewAnahitaNode()
	amos.ID, amos.Type = 100, constants.NodeActorPersonEntityType
	amos.URI = "https://rocinante.example/users/amos"
	post := entities.NewAnahitaNode()
	post.ID, post.Type, post.CreatedBy = 101, constants.NodeMediumNoteEntityType, 100
	post.URI = "https://rocinante.example/notes/1"
	w.nodes.people = append(w.nodes.people, amos, post)
	w.actors.kept[100] = &repositories.RemoteActor{
		NodeID: 100, URI: amos.URI,
		Inbox: amos.URI + "/inbox", SharedInbox: "https://rocinante.example/inbox",
	}
	return w
}

func (w *inboxWorld) report(body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, servicecalls.ReportsPath, strings.NewReader(body))
	rec := httptest.NewRecorder()
	w.h.internalReport(rec, req)
	return rec
}

func TestAReportIsSentAsAFlagFromTheServer(t *testing.T) {
	w := reportWorld()
	rec := w.report(`{"target_id":101,"content":"Spam. Sells boots"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "rocinante.example") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if len(w.queue.sent) != 1 {
		t.Fatalf("queued %d", len(w.queue.sent))
	}
	sent := w.queue.sent[0]
	if sent.actorID != instanceNodeID || sent.target != "https://rocinante.example/inbox" {
		t.Errorf("from %d to %s", sent.actorID, sent.target)
	}
	flag := sent.payload
	objects, _ := flag["object"].([]any)
	if flag["type"] != "Flag" || flag["actor"] != w.h.addresses.Instance() || flag["content"] != "Spam. Sells boots" ||
		len(objects) != 2 || objects[0] != "https://rocinante.example/users/amos" || objects[1] != "https://rocinante.example/notes/1" {
		t.Errorf("flag %+v", flag)
	}
}

func TestOnlyWhatIsFromTheFediverseCanBeSentOn(t *testing.T) {
	w := reportWorld()
	if rec := w.report(`{"target_id":7}`); rec.Code != http.StatusNotFound {
		t.Errorf("somebody from here: %d", rec.Code)
	}
	delete(w.actors.kept, 100)
	if rec := w.report(`{"target_id":101}`); rec.Code != http.StatusNotFound {
		t.Errorf("nobody kept: %d", rec.Code)
	}
	if len(w.queue.sent) != 0 {
		t.Errorf("queued %d", len(w.queue.sent))
	}
}

func TestNothingIsSentToARefusedServer(t *testing.T) {
	w := reportWorld()
	w.blocks.domains["rocinante.example"] = ""
	if rec := w.report(`{"target_id":100}`); rec.Code != http.StatusForbidden || len(w.queue.sent) != 0 {
		t.Errorf("%d, queued %d", rec.Code, len(w.queue.sent))
	}
}
