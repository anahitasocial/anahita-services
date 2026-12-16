package handlers

import (
	"context"
	"testing"
	"time"

	"anahita-libs/data/entities"
	anthperms "curation/cmd/api/permissions"
	"curation/config"
	"curation/constants"
	"curation/data/repositories"
)

// fakeRecordings keeps the recordings in memory.
type fakeRecordings struct {
	kept map[int64]*repositories.Recording
}

func (f *fakeRecordings) Add(recording *repositories.Recording) error {
	c := *recording
	f.kept[recording.TimelineID] = &c
	return nil
}

func (f *fakeRecordings) Read(id int64) (*repositories.Recording, error) {
	return f.kept[id], nil
}

func (f *fakeRecordings) Due(now time.Time, limit int) ([]*repositories.Recording, error) {
	due := []*repositories.Recording{}
	for _, each := range f.kept {
		if !each.NextAt.After(now) {
			due = append(due, each)
		}
	}
	return due, nil
}

func (f *fakeRecordings) Gathered(id int64, gathered []int64, next time.Time) error {
	f.kept[id].Gathered, f.kept[id].NextAt = gathered, next
	return nil
}

func (f *fakeRecordings) Delete(id int64) error {
	delete(f.kept, id)
	return nil
}

func (f *fakeRecordings) TakeTurn(context.Context) (func(), error) { return func() {}, nil }

// recordingNodes reads the timeline and whoever made it.
type recordingNodes struct {
	*fakeGraphNode
	nodes map[int64]*entities.AnahitaNode
}

func (f *recordingNodes) Read(id int64) (*entities.AnahitaNode, error) {
	if n, ok := f.nodes[id]; ok {
		return n, nil
	}
	return entities.NewAnahitaNode(), nil
}

// recordingWorld is Naomi's timeline of Ceres Station's conference, being
// recorded hourly from its opening to its closing.
func recordingWorld(posts ...*entities.AnahitaNode) (*CollectionHandler, *fakeFeed, *fakeRecordings) {
	h, feed := generateWorld(posts...)
	h.Config = &config.Config{RecordingEvery: []string{"hourly", "daily"}, RecordingDays: 10}
	// The real rules: the maker's own, with no session to carry them.
	h.Perms = anthperms.NewPermissions()
	recordings := &fakeRecordings{kept: map[int64]*repositories.Recording{}}
	h.Recordings = recordings
	timeline := node(walks, constants.NodeMediumTimelineType, naomi, naomi)
	maker := node(naomi, "node.actor.person-service.person.v1", naomi, naomi)
	maker.Enabled = true
	h.Srv.GraphNodeGRPC = &recordingNodes{
		fakeGraphNode: &fakeGraphNode{},
		nodes:         map[int64]*entities.AnahitaNode{walks: timeline, naomi: maker},
	}
	return h, feed, recordings
}

func heldIDs(edges []*entities.AnahitaEdge) []int64 {
	ids := []int64{}
	for _, edge := range edges {
		ids = append(ids, edge.NodeBID)
	}
	return ids
}

// THE RULE THIS GUARDS (anahita-web roadmap row 206): a timeline being
// recorded is gathered again at its time, and what was never put in goes
// in; one its maker took out stays out; it stops at its end.
func TestARecordingTimelineIsGatheredAgainUntilItsEnd(t *testing.T) {
	h, feed, recordings := recordingWorld()
	edges := h.Srv.GraphEdgeGRPC.(*fakeEdges)
	req := generating(opening, closing)
	req.Every = "hourly"

	// Made at 10, with what was posted by then: one post, and one more
	// that its maker then took out.
	at := opening.Add(time.Hour)
	if refusal := h.recordingRefusal(req, at); refusal != nil {
		t.Fatalf("refused: %+v", refusal)
	}
	if err := h.startRecording(node(walks, constants.NodeMediumTimelineType, naomi, naomi), req,
		[]*entities.AnahitaNode{posted(2, opening.Add(10*time.Minute)), posted(3, opening.Add(20*time.Minute))},
		&entities.Viewer{ID: naomi}, at); err != nil {
		t.Fatal(err)
	}
	edges.held = append(edges.held, citation("", constants.NodeMediumTimelineType, walks, 2, 1))
	if next := recordings.kept[walks].NextAt; !next.Equal(at.Add(time.Hour)) {
		t.Fatalf("next at %v", next)
	}

	// At 11: one more was posted, and one came late from another server.
	feed.posts = []*entities.AnahitaNode{
		posted(5, opening.Add(90*time.Minute)), posted(3, opening.Add(20*time.Minute)),
		posted(4, opening.Add(15*time.Minute)), posted(2, opening.Add(10*time.Minute)),
	}
	h.recordDue(context.Background(), at.Add(time.Hour))
	if got := heldIDs(edges.held); len(got) != 3 || got[1] != 4 || got[2] != 5 {
		t.Fatalf("held %v, want 2, then 4 and 5, and not 3, taken out", got)
	}

	// Not yet due: nothing.
	h.recordDue(context.Background(), at.Add(90*time.Minute))
	if len(edges.held) != 3 {
		t.Fatalf("gathered before its time: %v", heldIDs(edges.held))
	}

	// Its last gathering, at its end: it stops.
	h.recordDue(context.Background(), closing)
	if _, still := recordings.kept[walks]; still {
		t.Fatal("still recording after its end")
	}
}

// THE RULE THIS GUARDS: a recording is what the server allows: a way of
// recording it offers, and an end still to come, not too far ahead.
func TestARecordingIsWhatTheServerAllows(t *testing.T) {
	h, _, _ := recordingWorld()
	h.Config.RecordingEvery = []string{"daily"}
	at := opening.Add(time.Hour)
	for _, c := range []struct {
		what  string
		every string
		end   time.Time
		want  string
	}{
		{"hourly, where only daily is allowed", "hourly", closing, ErrEveryInvalid},
		{"an end already past", "daily", opening.Add(30 * time.Minute), ErrEveryInvalid},
		{"an end eleven days ahead", "daily", at.AddDate(0, 0, 11), ErrRecordingTooLong},
		{"daily, to the closing", "daily", closing, ""},
	} {
		req := generating(opening, c.end)
		req.Every = c.every
		got := ""
		if refusal := h.recordingRefusal(req, at); refusal != nil {
			got = refusal.Error
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
}
