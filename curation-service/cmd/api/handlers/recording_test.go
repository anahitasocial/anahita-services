package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"anahita-libs/data/entities"
	anthperms "curation/cmd/api/permissions"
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

func (f *fakeRecordings) Running(ids []int64) ([]*repositories.Recording, error) {
	running := []*repositories.Recording{}
	for _, id := range ids {
		if each := f.kept[id]; each != nil && each.RunUntil != nil {
			running = append(running, each)
		}
	}
	return running, nil
}

func (f *fakeRecordings) Due(now time.Time, limit int) ([]*repositories.Recording, error) {
	due := []*repositories.Recording{}
	for _, each := range f.kept {
		if each.NextAt != nil && !each.NextAt.After(now) {
			due = append(due, each)
		}
	}
	return due, nil
}

func (f *fakeRecordings) Gathered(id int64, gathered []int64, next time.Time) error {
	if f.kept[id].RunUntil != nil {
		f.kept[id].Gathered, f.kept[id].NextAt = gathered, &next
	}
	return nil
}

func (f *fakeRecordings) Run(id int64, from, until, next time.Time) error {
	f.kept[id].RunFrom, f.kept[id].RunUntil, f.kept[id].NextAt = &from, &until, &next
	return nil
}

func (f *fakeRecordings) Stop(id int64) error {
	f.kept[id].RunFrom, f.kept[id].RunUntil, f.kept[id].NextAt = nil, nil, nil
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

// record runs a recording again from at, as Record does.
func recordAgain(t *testing.T, h *CollectionHandler, recordings *fakeRecordings, at time.Time) {
	t.Helper()
	kept := recordings.kept[walks]
	until := runUntil(at, kept.Days, kept.End)
	if err := recordings.Run(walks, at, until, at); err != nil {
		t.Fatal(err)
	}
	if err := h.record(recordings.kept[walks], at, nil); err != nil {
		t.Fatal(err)
	}
}

// THE RULE THIS GUARDS (anahita-web roadmap rows 206 and 220): a recorded
// timeline is gathered again while it records, and what was never put in
// goes in; one its maker took out stays out. Stopped, nothing goes in;
// Record again reads its whole window, what was posted while it was
// stopped too. Its days up, it stops, and stays, for Record.
func TestARecordedTimelineIsGatheredWhileItRecords(t *testing.T) {
	h, feed, recordings := recordingWorld()
	edges := h.Srv.GraphEdgeGRPC.(*fakeEdges)
	req := &GenerateRequest{
		Definition: generating(opening, closing).Definition,
		Start:      opening.Format(time.RFC3339),
		Days:       1,
	}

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
	kept := recordings.kept[walks]
	if kept.Every != "hourly" || !kept.NextAt.Equal(at.Add(time.Hour)) || !kept.RunUntil.Equal(at.AddDate(0, 0, 1)) {
		t.Fatalf("kept %s, next %v, until %v", kept.Every, kept.NextAt, kept.RunUntil)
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

	// Stopped at 12, then something is posted at 13: nothing goes in.
	if err := recordings.Stop(walks); err != nil {
		t.Fatal(err)
	}
	feed.posts = append([]*entities.AnahitaNode{posted(6, opening.Add(4*time.Hour))}, feed.posts...)
	h.recordDue(context.Background(), opening.Add(5*time.Hour))
	if len(edges.held) != 3 {
		t.Fatalf("gathered while stopped: %v", heldIDs(edges.held))
	}

	// Record at 15: the whole window, what was posted at 13 too.
	recordAgain(t, h, recordings, opening.Add(6*time.Hour))
	if got := heldIDs(edges.held); len(got) != 4 || got[3] != 6 {
		t.Fatalf("held %v, want 6 gathered on Record", got)
	}

	// Its day up: it stops, and stays, for Record.
	h.recordDue(context.Background(), opening.Add(6*time.Hour).AddDate(0, 0, 1))
	kept = recordings.kept[walks]
	if kept == nil || kept.Recording() {
		t.Fatalf("after its days: %+v", kept)
	}
}

// THE RULE THIS GUARDS (row 220): a timeline of something past, its end
// set, keeps looking for posts that arrive late from other servers, within
// its window alone.
func TestARecordingOfThePastGathersWhatArrivesLate(t *testing.T) {
	h, feed, recordings := recordingWorld()
	edges := h.Srv.GraphEdgeGRPC.(*fakeEdges)
	req := generating(opening, closing)
	req.Days = 3

	at := later
	if err := h.startRecording(node(walks, constants.NodeMediumTimelineType, naomi, naomi), req,
		[]*entities.AnahitaNode{posted(2, opening.Add(time.Hour))}, &entities.Viewer{ID: naomi}, at); err != nil {
		t.Fatal(err)
	}
	edges.held = append(edges.held, citation("", constants.NodeMediumTimelineType, walks, 2, 1))
	if until := recordings.kept[walks].RunUntil; !until.Equal(at.AddDate(0, 0, 3)) {
		t.Fatalf("runs until %v, want three days from now", until)
	}

	// A day on: one from the conference arrived late, and one is new,
	// about it but after it.
	feed.posts = []*entities.AnahitaNode{
		posted(8, later.Add(time.Hour)), posted(7, opening.Add(2*time.Hour)), posted(2, opening.Add(time.Hour)),
	}
	h.recordDue(context.Background(), at.Add(time.Hour))
	if got := heldIDs(edges.held); len(got) != 2 || got[1] != 7 {
		t.Fatalf("held %v, want 2 and the late 7, not 8, after its end", got)
	}
}

// THE RULE THIS GUARDS: a recording is what the server allows: a way of
// recording it offers, and no more days than it lets a recording run. A
// start may be years back (the user, 2026-12-16).
func TestARecordingIsWhatTheServerAllows(t *testing.T) {
	h, _, _ := recordingWorld()
	h.Config.RecordingEvery = []string{"daily"}
	at := opening.Add(time.Hour)
	for _, c := range []struct {
		what  string
		start time.Time
		every string
		days  int
		want  string
	}{
		{"hourly, where only daily is allowed", opening, "hourly", 1, ErrEveryInvalid},
		{"eleven days", opening, "", 11, ErrRecordingTooLong},
		{"a start years back", at.AddDate(-16, 0, 0), "", 0, ""},
		{"ten days, daily by itself", opening, "", 10, ""},
		{"no days: made stopped", opening, "", 0, ""},
	} {
		req := generating(c.start, closing)
		req.End = ""
		req.Every, req.Days = c.every, c.days
		got := ""
		if refusal := h.recordingRefusal(req, at); refusal != nil {
			got = refusal.Error
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
	if way := h.way(""); way != "daily" {
		t.Errorf("by itself %q, want daily where only daily is allowed", way)
	}
	h.Recordings = nil
	if refusal := h.recordingRefusal(&GenerateRequest{Start: opening.Format(time.RFC3339), Days: 1}, at); refusal == nil || refusal.Error != ErrEveryInvalid {
		t.Errorf("recorded where the server records nothing: %+v", refusal)
	}
}

// THE RULE THIS GUARDS (row 220): a run ends after its days, or at the
// timeline's end if that comes first and is still to come.
func TestARunEndsAfterItsDaysOrAtItsEnd(t *testing.T) {
	soon := opening.Add(2 * time.Hour)
	if got := runUntil(opening, 3, nil); !got.Equal(opening.AddDate(0, 0, 3)) {
		t.Errorf("no end: %v", got)
	}
	if got := runUntil(opening, 3, &soon); !got.Equal(soon) {
		t.Errorf("an end sooner: %v", got)
	}
	past := opening.Add(-time.Hour)
	if got := runUntil(opening, 3, &past); !got.Equal(opening.AddDate(0, 0, 3)) {
		t.Errorf("an end past: %v", got)
	}
}

// THE RULE THIS GUARDS (row 220, the user, 2026-12-16): a recording its
// maker asked to be published when done publishes its draft when a run
// ends by itself; without asking, it stays a draft, for Publish.
func TestARecordingIsPublishedWhenDoneIfAsked(t *testing.T) {
	for _, asked := range []bool{true, false} {
		h, _, recordings := recordingWorld()
		media := h.Srv.MediaGRPC.(*fakeMedia)
		media.nodes[walks] = node(walks, constants.NodeMediumTimelineType, naomi, naomi)
		media.nodes[walks].Draft = true
		req := generating(opening, closing)
		req.Days, req.PublishWhenDone = 1, asked

		at := later
		if err := h.startRecording(node(walks, constants.NodeMediumTimelineType, naomi, naomi), req,
			nil, &entities.Viewer{ID: naomi}, at); err != nil {
			t.Fatal(err)
		}
		// Within its day: a draft still.
		h.recordDue(context.Background(), at.Add(time.Hour))
		if !media.nodes[walks].Draft {
			t.Fatalf("asked %v: published before it was done", asked)
		}
		h.recordDue(context.Background(), at.AddDate(0, 0, 1))
		if recordings.kept[walks].Recording() {
			t.Fatal("still recording after its day")
		}
		if media.nodes[walks].Draft == asked {
			t.Errorf("asked %v: draft %v after its day", asked, media.nodes[walks].Draft)
		}
	}
}

// THE RULE THIS GUARDS (row 220): a list asks once which of its timelines
// record, and hears only of those the viewer may change.
func TestRunningRecordingsAreTheirMakers(t *testing.T) {
	h, _, recordings := recordingWorld()
	media := h.Srv.MediaGRPC.(*fakeMedia)
	media.nodes[walks] = node(walks, constants.NodeMediumTimelineType, naomi, naomi)
	req := generating(opening, closing)
	req.Days = 2
	if err := h.startRecording(node(walks, constants.NodeMediumTimelineType, naomi, naomi), req,
		nil, &entities.Viewer{ID: naomi}, later); err != nil {
		t.Fatal(err)
	}

	running := func(as int64, ids string) (int, []int64) {
		rec := ask(h.RunningRecordings, as, nil, "ids="+ids, nil)
		got := RunningResponse{}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		found := []int64{}
		for _, each := range got.Recordings {
			found = append(found, each.ID)
		}
		return rec.Code, found
	}
	list := strconv.FormatInt(walks, 10) + "," + strconv.FormatInt(holdens, 10)
	if status, got := running(naomi, list); status != http.StatusOK || len(got) != 1 || got[0] != walks {
		t.Fatalf("Naomi: %d %v, want hers", status, got)
	}
	if _, got := running(holden, list); len(got) != 0 {
		t.Errorf("Holden hears of Naomi's: %v", got)
	}
	if err := recordings.Stop(walks); err != nil {
		t.Fatal(err)
	}
	if _, got := running(naomi, list); len(got) != 0 {
		t.Errorf("a stopped one listed: %v", got)
	}
	if status, _ := running(naomi, "1,x"); status != http.StatusBadRequest {
		t.Errorf("ids not numbers: %d", status)
	}
}

// THE RULE THIS GUARDS (row 220, the user, 2026-12-16): Record with terms
// records a timeline made by hand, or changes what a recorded one
// gathers. What is in it stays, without being put in twice; what its
// maker took out stays out; Publish when done is a draft's alone; terms
// that find too much change nothing; and it is its maker's to do.
func TestRecordWithTermsOnATimelineThatIsThere(t *testing.T) {
	h, feed, recordings := recordingWorld(
		posted(4, opening.Add(3*time.Hour)),
		posted(3, opening.Add(2*time.Hour)),
		posted(2, opening.Add(time.Hour)),
	)
	edges := h.Srv.GraphEdgeGRPC.(*fakeEdges)
	media := h.Srv.MediaGRPC.(*fakeMedia)
	media.nodes[walks] = node(walks, constants.NodeMediumTimelineType, naomi, naomi)
	// Made by hand, published, with one post in it already.
	edges.held = append(edges.held, citation("", constants.NodeMediumTimelineType, walks, 2, 1))
	params := map[string]int64{"id": walks}
	record := func(as int64, generate *GenerateRequest) *httptest.ResponseRecorder {
		return ask(h.StartRecording, as, params, "", StartRecordingRequest{Generate: generate})
	}

	req := generating(opening, closing)
	req.End = ""
	req.Days, req.PublishWhenDone = 2, true
	if rec := record(holden, req); rec.Code != http.StatusNotFound {
		t.Fatalf("Holden records Naomi's: %d", rec.Code)
	}
	rec := record(naomi, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Record: %d %s", rec.Code, rec.Body)
	}
	if got := heldIDs(edges.held); len(got) != 3 || got[0] != 2 || got[1] != 3 || got[2] != 4 {
		t.Fatalf("held %v, want 2, then 3 and 4", got)
	}
	kept := recordings.kept[walks]
	if kept == nil || !kept.Recording() || kept.Days != 2 || kept.PublishWhenDone {
		t.Fatalf("kept %+v: recording for 2 days, not to be published, as it is", kept)
	}

	// She takes 4 out, then changes what it gathers, to be gathered once.
	edges.held = edges.held[:2]
	feed.posts = append([]*entities.AnahitaNode{posted(5, opening.Add(4*time.Hour))}, feed.posts...)
	req.Days = 0
	if rec := record(naomi, req); rec.Code != http.StatusOK {
		t.Fatalf("Capture: %d %s", rec.Code, rec.Body)
	}
	if got := heldIDs(edges.held); len(got) != 3 || got[2] != 5 {
		t.Fatalf("held %v, want 5 in and 4 still out", got)
	}
	if kept := recordings.kept[walks]; kept == nil || kept.Recording() {
		t.Fatalf("gathered once, then still recording: %+v", kept)
	}

	// Terms finding more than a timeline holds: nothing changes.
	many := []*entities.AnahitaNode{}
	for i := range constants.MaxItems + 1 {
		many = append([]*entities.AnahitaNode{posted(int64(1000+i), opening.Add(time.Duration(i)*time.Second))}, many...)
	}
	feed.posts = many
	req.Days = 1
	if rec := record(naomi, req); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("too many: %d", rec.Code)
	}
	if len(edges.held) != 3 || recordings.kept[walks].Recording() {
		t.Fatalf("changed by terms refused: %v", heldIDs(edges.held))
	}

	// Its maker reads its terms back, to change them.
	read := ask(h.ReadRecording, naomi, params, "", nil)
	got := RecordingResponse{}
	_ = json.Unmarshal(read.Body.Bytes(), &got)
	if read.Code != http.StatusOK || !strings.Contains(string(got.Definition), "ceres") {
		t.Fatalf("read back: %d %s", read.Code, got.Definition)
	}
}
