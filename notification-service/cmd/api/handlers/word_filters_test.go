package handlers

import (
	"testing"

	"anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	an_services "anahita-libs/data/services"

	"notification/data/entities"
	"notification/data/services"
)

type filteringActors struct {
	an_services.ActorsGRPCInterface
	filters []an_entities.WordFilter
}

func (f *filteringActors) ReadWordFilters(personID int64) ([]an_entities.WordFilter, error) {
	return f.filters, nil
}

// THE RULE THIS GUARDS (roadmap row 211 of anahita-web): a notification
// about a post the reader's Hide filter matches goes; one a Warn filter
// matches says so; the reply is matched for a reply; the reader's own
// posts are never filtered; filters set elsewhere do nothing here.
func TestWordFiltersOnNotifications(t *testing.T) {
	const naomi = 1
	note := func(id, by int64, body string) *an_entities.AnahitaNode {
		return &an_entities.AnahitaNode{ID: id, CreatedBy: by, OwnerID: by, Type: constants.NodeMediumNoteEntityType, Body: body}
	}
	nodes := map[int64]*an_entities.AnahitaNode{
		10: note(10, 2, "Spoilers for the finale"),
		11: note(11, naomi, "My own finale post"),
		12: note(12, 2, "Gossip from Tycho"),
		13: note(13, 3, "A reply about the protomolecule"),
	}
	notifications := []*entities.Notification{
		{ID: 1, Object: nodes[10]},
		{ID: 2, Object: nodes[11]},
		{ID: 3, Object: nodes[12]},
		{ID: 4, Object: nodes[11], CommentID: 13},
		{ID: 5, Object: &an_entities.AnahitaNode{ID: 99, Type: constants.NodeActorPersonEntityType, Name: "finale"}},
	}
	filters := []an_entities.WordFilter{
		{ID: 1, Name: "Spoilers", Action: "hide", Places: []string{"notifications"}, Words: []an_entities.FilterWord{{Text: "finale"}}, Posts: []int64{}},
		{ID: 2, Name: "Gossip", Action: "warn", Places: []string{"notifications"}, Words: []an_entities.FilterWord{{Text: "gossip"}}, Posts: []int64{}},
		{ID: 3, Name: "Science", Action: "warn", Places: []string{"notifications"}, Words: []an_entities.FilterWord{{Text: "protomolecule"}}, Posts: []int64{}},
		{ID: 4, Name: "Elsewhere", Action: "hide", Places: []string{"feeds"}, Words: []an_entities.FilterWord{{Text: "tycho"}}, Posts: []int64{}},
	}
	h := &notificationHandler{Env: &Env{Srv: &services.Services{ActorsGRPC: &filteringActors{filters: filters}}}}

	viewer := an_entities.NewViewer()
	viewer.ID = naomi
	kept, hidden := h.filterWords(notifications, nodes, viewer)

	ids := []int64{}
	for _, n := range kept {
		ids = append(ids, n.ID)
	}
	if hidden != 1 || len(ids) != 4 || ids[0] != 2 || ids[1] != 3 || ids[2] != 4 || ids[3] != 5 {
		t.Fatalf("kept %v, %d hidden", ids, hidden)
	}
	if kept[0].Filtered != nil {
		t.Error("her own post was filtered")
	}
	if len(kept[1].Filtered) != 1 || kept[1].Filtered[0].Name != "Gossip" || kept[1].Filtered[0].Words[0] != "gossip" {
		t.Errorf("warned %+v", kept[1].Filtered)
	}
	if len(kept[2].Filtered) != 1 || kept[2].Filtered[0].Name != "Science" {
		t.Errorf("the reply was not matched: %+v", kept[2].Filtered)
	}
	if kept[3].Filtered != nil {
		t.Error("a profile was matched as a post")
	}
}
