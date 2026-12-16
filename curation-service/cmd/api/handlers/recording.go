package handlers

import (
	"context"
	"log"
	"net/http"
	"slices"
	"time"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/responses"
	"anahita-libs/timelines"
	"curation/constants"
	"curation/data/repositories"

	"github.com/labstack/echo/v4"
)

// A recorded timeline (anahita-web roadmap rows 206 and 220): made with
// terms, a start now or in the past, an end if its maker says, and how many
// days it records. What its window holds is in it from the start; then,
// while it records, it is gathered again every hour, or every day where the
// server allows only that, until its days are up, or its end comes first.
// Each time its whole window is read again, as its maker may see it, and
// what was never gathered into it is put in: a post that came late from
// another server gets in, and one its maker took out stays out. Stop stops
// it and Record runs it again, for its days, from then. It stops by itself
// too when it holds a timeline's 100 posts, or its terms find more than
// that. What the server allows is its own to say (CURATION_RECORDING_EVERY,
// CURATION_RECORDING_DAYS, CURATION_RECORDING_BACK_DAYS).

// Why a recording is refused.
const (
	ErrEveryInvalid     = "every_invalid"
	ErrRecordingTooLong = "recording_too_long"
	ErrStartTooEarly    = "start_too_early"
)

// Every is how long each way of recording waits between gatherings.
var every = map[string]time.Duration{
	"hourly": time.Hour,
	"daily":  24 * time.Hour,
}

// recordingsDue is how many recordings are gathered at a turn.
const recordingsDue = 20

// RecordingLimits is what the server allows a recording.
type RecordingLimits struct {
	// How often it may be gathered again: "hourly", "daily", or both;
	// none, and nothing is recorded.
	Every []string `json:"every"`
	// How many days each Record runs at most.
	Days int `json:"days"`
	// How far back its start may be, in days.
	BackDays int `json:"back_days"`
}

// RecordingRequest names a timeline.
type RecordingRequest struct {
	// The timeline's id.
	ID int64 `param:"id" validate:"required,numeric"`
}

// RecordingResponse is a timeline's recording, for whoever may change it.
type RecordingResponse struct {
	// Whether it is recording now.
	Recording bool `json:"recording"`
	// Its window: from its start until its end, or, with none, now.
	Start time.Time  `json:"start"`
	End   *time.Time `json:"end"`
	// How many days each Record runs.
	Days  int    `json:"days"`
	Every string `json:"every"`
	// The run under way, from when until when, and its next gathering;
	// null while it is stopped.
	RunFrom  *time.Time `json:"run_from"`
	RunUntil *time.Time `json:"run_until"`
	Next     *time.Time `json:"next"`
}

// way is how a recording gathers: what was asked, if the server allows
// it; with nothing asked, hourly where it may, else daily. "" when the
// server allows neither, or not what was asked.
func (h *CollectionHandler) way(asked string) string {
	if h.Recordings == nil {
		return ""
	}
	allowed := h.Config.GetRecordingEvery()
	if asked != "" {
		if slices.Contains(allowed, asked) {
			return asked
		}
		return ""
	}
	for _, each := range []string{"hourly", "daily"} {
		if slices.Contains(allowed, each) {
			return each
		}
	}
	return ""
}

// recordingRefusal says why a timeline cannot be made, or recorded, as
// asked, or nil.
func (h *CollectionHandler) recordingRefusal(req *GenerateRequest, now time.Time) *responses.Refusal {
	if start, err := time.Parse(time.RFC3339, req.Start); err == nil &&
		start.Before(now.AddDate(0, 0, -h.Config.GetRecordingBackDays())) {
		return &responses.Refusal{Error: ErrStartTooEarly, Description: "a start no further back than this server allows (GET /timelines/recording)"}
	}
	if req.Days == 0 && req.Every == "" {
		return nil
	}
	if h.way(req.Every) == "" {
		return &responses.Refusal{Error: ErrEveryInvalid, Description: "not a way of recording this server allows (GET /timelines/recording)"}
	}
	if req.Days > h.Config.GetRecordingDays() {
		return &responses.Refusal{Error: ErrRecordingTooLong, Description: "more days than this server lets a recording run (GET /timelines/recording)"}
	}
	return nil
}

// runUntil is when a run begun now ends: after its days, or at the
// timeline's end if that comes first and is still to come.
func runUntil(now time.Time, days int, end *time.Time) time.Time {
	until := now.AddDate(0, 0, days)
	if end != nil && end.After(now) && end.Before(until) {
		return *end
	}
	return until
}

// startRecording keeps a timeline made with terms, to be recorded: running
// for its days when they were given, stopped otherwise, for Record to run.
// Nothing is kept where the server records nothing.
func (h *CollectionHandler) startRecording(timeline *entities.AnahitaNode, req *GenerateRequest, found []*entities.AnahitaNode, viewer *entities.Viewer, now time.Time) error {
	way := h.way(req.Every)
	if way == "" {
		return nil
	}
	start, _ := time.Parse(time.RFC3339, req.Start)
	var end *time.Time
	if req.End != "" {
		if until, err := time.Parse(time.RFC3339, req.End); err == nil {
			end = &until
		}
	}
	gathered := make([]int64, 0, len(found))
	for _, post := range found {
		gathered = append(gathered, post.ID)
	}
	days := req.Days
	if days == 0 && req.Every != "" {
		// Asked for in row 206's way, with how often and an end: recorded
		// for as long as the server allows, or until that end.
		days = h.Config.GetRecordingDays()
	}
	recording := &repositories.Recording{
		TimelineID: timeline.ID,
		MakerID:    viewer.ID,
		Definition: req.Definition,
		Start:      start,
		End:        end,
		Days:       max(days, 1),
		Every:      way,
		Gathered:   gathered,
	}
	if days > 0 {
		until := runUntil(now, days, end)
		next := nextGathering(way, now, until)
		recording.RunFrom, recording.RunUntil, recording.NextAt = &now, &until, &next
	} else {
		recording.Days = h.Config.GetRecordingDays()
	}
	return h.Recordings.Add(recording)
}

// nextGathering is when a recording is next gathered: after its wait, or
// at the end of its run, whichever comes first, so that its last hour is
// gathered too.
func nextGathering(way string, now, until time.Time) time.Time {
	next := now.Add(every[way])
	if next.After(until) {
		return until
	}
	return next
}

// GetRecordingLimits says what the server allows a recording.
func (h *CollectionHandler) GetRecordingLimits(c echo.Context) error {
	if !h.kind.Dated {
		return c.NoContent(http.StatusNotFound)
	}
	limits := RecordingLimits{
		Every:    []string{},
		Days:     h.Config.GetRecordingDays(),
		BackDays: h.Config.GetRecordingBackDays(),
	}
	if h.Recordings != nil {
		limits.Every = h.Config.GetRecordingEvery()
	}
	return c.JSON(http.StatusOK, limits)
}

// readRecording is a timeline's recording, and the viewer, for whoever
// may change the timeline; 404 when it has none.
func (h *CollectionHandler) readRecording(c echo.Context) (*repositories.Recording, *entities.Viewer, int) {
	req := &RecordingRequest{}
	if !h.kind.Dated || h.Recordings == nil || !an_handlers.Bound(c, req) {
		return nil, nil, http.StatusNotFound
	}
	viewer := getViewer(c)
	timeline, status := h.readCollection(req.ID, viewer)
	if status != 0 {
		return nil, nil, status
	}
	if !h.mayChange(timeline, viewer) {
		return nil, nil, http.StatusNotFound
	}
	recording, err := h.Recordings.Read(timeline.ID)
	if err != nil {
		log.Println(err)
		return nil, nil, http.StatusInternalServerError
	}
	if recording == nil {
		return nil, nil, http.StatusNotFound
	}
	return recording, viewer, 0
}

func recordingResponse(recording *repositories.Recording) RecordingResponse {
	return RecordingResponse{
		Recording: recording.Recording(),
		Start:     recording.Start,
		End:       recording.End,
		Days:      recording.Days,
		Every:     recording.Every,
		RunFrom:   recording.RunFrom,
		RunUntil:  recording.RunUntil,
		Next:      recording.NextAt,
	}
}

// ReadRecording is a timeline's recording, for whoever may change it.
func (h *CollectionHandler) ReadRecording(c echo.Context) error {
	recording, _, status := h.readRecording(c)
	if status != 0 {
		return c.NoContent(status)
	}
	return c.JSON(http.StatusOK, recordingResponse(recording))
}

// StartRecording is Record: a run for the timeline's days from now, or
// until its end if that comes first, gathered at once, then again at its
// times. Its whole window is read, what was posted while it was stopped
// too.
func (h *CollectionHandler) StartRecording(c echo.Context) error {
	recording, viewer, status := h.readRecording(c)
	if status != 0 {
		return c.NoContent(status)
	}
	way := h.way(recording.Every)
	if way == "" {
		way = h.way("")
	}
	if way == "" {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{Error: ErrEveryInvalid, Description: "this server records nothing (GET /timelines/recording)"})
	}
	if h.gatheringExceeded(viewer) {
		return c.NoContent(http.StatusTooManyRequests)
	}
	now := time.Now()
	days := min(recording.Days, h.Config.GetRecordingDays())
	until := runUntil(now, days, recording.End)
	if err := h.Recordings.Run(recording.TimelineID, now, until, now); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	recording.Every, recording.RunFrom, recording.RunUntil, recording.NextAt = way, &now, &until, &now
	if err := h.record(recording, now); err != nil {
		log.Printf("recording timeline %d: %v", recording.TimelineID, err)
	}
	recording, err := h.Recordings.Read(recording.TimelineID)
	if err != nil || recording == nil {
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, recordingResponse(recording))
}

// StopRecording is Stop: nothing more is gathered until Record; what it
// gathered stays.
func (h *CollectionHandler) StopRecording(c echo.Context) error {
	recording, _, status := h.readRecording(c)
	if status != 0 {
		return c.NoContent(status)
	}
	if err := h.Recordings.Stop(recording.TimelineID); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.NoContent(http.StatusNoContent)
}

// Record gathers, every minute, the recordings whose time has come, in
// one copy of the service at a time, until ctx is done.
func (h *CollectionHandler) Record(ctx context.Context) {
	if h.Recordings == nil {
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.recordDue(ctx, time.Now())
		}
	}
}

// recordDue gathers the recordings whose time has come, if it is this
// copy's turn.
func (h *CollectionHandler) recordDue(ctx context.Context, now time.Time) {
	give, err := h.Recordings.TakeTurn(ctx)
	if err != nil {
		log.Println("recording:", err)
		return
	}
	if give == nil {
		return
	}
	defer give()

	due, err := h.Recordings.Due(now, recordingsDue)
	if err != nil {
		log.Println("recording:", err)
		return
	}
	for _, recording := range due {
		if err := h.record(recording, now); err != nil {
			log.Printf("recording timeline %d: %v", recording.TimelineID, err)
		}
	}
}

// record gathers one recording: what its terms find that was never put in
// goes in, and it waits for its next gathering, or stops.
func (h *CollectionHandler) record(recording *repositories.Recording, now time.Time) error {
	// Why it stops is logged: nobody is there to be told. It stays,
	// stopped, for Record.
	stop := func(why string) error {
		log.Printf("recording timeline %d: stopped, %s", recording.TimelineID, why)
		return h.Recordings.Stop(recording.TimelineID)
	}
	if recording.RunUntil == nil {
		return nil
	}

	timeline, err := h.Srv.GraphNodeGRPC.Read(recording.TimelineID)
	if err != nil || timeline == nil || timeline.ID == 0 || timeline.DeletedAt != nil {
		log.Printf("recording timeline %d: the timeline is gone", recording.TimelineID)
		return h.Recordings.Delete(recording.TimelineID)
	}
	maker, err := h.Srv.GraphNodeGRPC.Read(recording.MakerID)
	if err != nil || maker == nil || maker.ID == 0 || !maker.Enabled {
		return stop("its maker is gone")
	}
	viewer := entities.NewViewer()
	viewer.ID, viewer.PersonType, viewer.Username = maker.ID, maker.PersonType, maker.Alias
	viewer.Authenticated = true
	// What its maker's own session would carry to read posts and change
	// the timeline; the checks below are theirs.
	viewer.Scopes = []string{libs.OAuthScopeMediaRead, libs.OAuthScopeMediaWrite}
	// One who may no longer change it, records it no more.
	if !h.mayChange(timeline, viewer) {
		return stop("its maker may no longer change it")
	}

	window := &GenerateRequest{
		Definition: recording.Definition,
		Start:      recording.Start.UTC().Format(time.RFC3339),
	}
	if recording.End != nil {
		window.End = recording.End.UTC().Format(time.RFC3339)
	}
	found := h.gather(window, viewer, now)
	if found.refusal != nil || found.tooMany {
		// Terms no longer allowed, or finding more than a timeline holds:
		// it keeps what it has.
		return stop("its terms find too many, or are refused")
	}
	if found.status != 0 {
		// Tried again at its next time.
		return h.Recordings.Gathered(recording.TimelineID, recording.Gathered, nextGathering(recording.Every, now, *recording.RunUntil))
	}

	held, err := h.items(timeline.ID)
	if err != nil {
		return err
	}
	in := map[int64]bool{}
	last := int32(0)
	for _, edge := range held {
		in[edge.NodeBID] = true
		if edge.Ordering > last {
			last = edge.Ordering
		}
	}
	for _, id := range recording.Gathered {
		in[id] = true
	}
	fresh := []*entities.AnahitaNode{}
	for _, post := range found.posts {
		if !in[post.ID] {
			fresh = append(fresh, post)
		}
	}
	full := false
	if room := constants.MaxItems - len(held); len(fresh) >= room {
		fresh, full = fresh[:max(room, 0)], true
	}

	gathered := recording.Gathered
	if len(fresh) > 0 {
		edges := make([]*entities.AnahitaEdge, 0, len(fresh))
		for i, post := range fresh {
			edges = append(edges, &entities.AnahitaEdge{
				Type:       libs.EdgeMediumCitationType,
				NodeAID:    timeline.ID,
				NodeAType:  timeline.Type,
				NodeBID:    post.ID,
				NodeBType:  post.Type,
				Meta:       timelines.Meta(timelines.Of(post.CreatedAt)),
				CreatedBy:  viewer.ID,
				ModifiedBy: viewer.ID,
				Ordering:   last + int32(i) + 1,
			})
		}
		added, err := h.Srv.GraphEdgeGRPC.BatchAdd(edges)
		if err != nil {
			return err
		}
		if err := h.arrange(append(held, added...), viewer); err != nil {
			return err
		}
		for _, post := range fresh {
			gathered = append(gathered, post.ID)
			// Its author is told, as when a post is put in by hand.
			h.publishItem(event.EventFormatEdgeItemAdded, timeline, post.ID, post.CreatedBy, viewer.ID, viewer)
		}
	}

	if full {
		if err := h.Recordings.Gathered(recording.TimelineID, gathered, now); err != nil {
			return err
		}
		return stop("it holds a timeline's posts")
	}
	if !now.Before(*recording.RunUntil) {
		if err := h.Recordings.Gathered(recording.TimelineID, gathered, now); err != nil {
			return err
		}
		return stop("its days are up")
	}
	return h.Recordings.Gathered(recording.TimelineID, gathered, nextGathering(recording.Every, now, *recording.RunUntil))
}
