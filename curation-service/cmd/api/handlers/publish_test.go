package handlers

import (
	"net/http"
	"testing"

	"anahita-libs/data/entities"
)

// An edit kept where it is read, as the graph does.
func (f *fakeMedia) Edit(node *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	f.nodes[node.ID] = node
	return node, nil
}

// THE RULE THIS GUARDS (decisions 50 and 51, the user, 2026-12-07): a
// draft collection is published by whoever made it, once; anybody else's
// is not there to them, and one published already is a conflict.
func TestADraftCollectionIsPublishedByWhoeverMadeIt(t *testing.T) {
	h, _ := world(amosNote)
	media := h.Srv.MediaGRPC.(*fakeMedia)
	media.nodes[walks].Draft = true

	publish := func(as int64) int {
		return ask(h.Publish, as, map[string]int64{"id": walks}, "", nil).Code
	}
	if status := publish(holden); status != http.StatusForbidden && status != http.StatusNotFound {
		t.Errorf("Holden publishes Naomi's draft: %d", status)
	}
	if !media.nodes[walks].Draft {
		t.Fatal("published by somebody else")
	}
	if status := publish(naomi); status != http.StatusOK || media.nodes[walks].Draft {
		t.Fatalf("Naomi publishes hers: %d, draft %v", status, media.nodes[walks].Draft)
	}
	if status := publish(naomi); status != http.StatusConflict {
		t.Errorf("published again: %d; want 409", status)
	}
}
