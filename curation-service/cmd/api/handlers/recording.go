package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/feeds"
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
// CURATION_RECORDING_DAYS). A start may be as far back as its maker
// likes: a window is read only until it finds more than a timeline holds.

// Why a recording is refused.
const (
	ErrEveryInvalid     = "every_invalid"
	ErrRecordingTooLong = "recording_too_long"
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
}

// RecordingRequest names a timeline.
type RecordingRequest struct {
	// The timeline's id.
	ID int64 `param:"id" validate:"required,numeric"`
}

// StartRecordingRequest is Record: the timeline, and, to record one made
// by hand or to change what one gathers, its terms and times.
type StartRecordingRequest struct {
	// The timeline's id, from its address alone.
	ID int64 `param:"id" json:"-" validate:"required,numeric"`
	// What it gathers from now, as when a timeline is made with terms;
	// left out, it records as it was asked to when made. With days, it
	// runs for them from now; without, its window is gathered once, and it
	// stays stopped. Posts already in it stay; those taken out stay out.
	Generate *GenerateRequest `json:"generate"`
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
	// Whether its draft is published when a run ends by itself.
	PublishWhenDone bool `json:"publish_when_done"`
	// What it gathers, as a custom feed's definition, and the people and
	// places it names that the viewer may see, to change it by.
	Definition json.RawMessage       `json:"definition"`
	References []*responses.NodeItem `json:"references,omitempty"`
}

// RunningRequest names the timelines of a list, to say which record.
type RunningRequest struct {
	// Their ids, by commas: "184232,184233", at most 50.
	IDs string `query:"ids" validate:"required,max=1000"`
}

// RunningRecording is one timeline's run under way.
type RunningRecording struct {
	ID       int64     `json:"id"`
	RunFrom  time.Time `json:"run_from"`
	RunUntil time.Time `json:"run_until"`
}

// RunningResponse is which of a list's timelines record, of those the
// viewer may change.
type RunningResponse struct {
	Recordings []RunningRecording `json:"recordings"`
}

// runningMost is how many timelines one asks about at once: a page of a
// list, and some.
const runningMost = 50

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

		PublishWhenDone: req.PublishWhenDone,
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

// ReadRecordingLimits says what the server allows a recording.
func (h *CollectionHandler) ReadRecordingLimits(c echo.Context) error {
	if !h.kind.Dated {
		return c.NoContent(http.StatusNotFound)
	}
	limits := RecordingLimits{
		Every: []string{},
		Days:  h.Config.GetRecordingDays(),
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
	recording, status := h.recordingFor(req.ID, viewer)
	return recording, viewer, status
}

// recordingFor is a timeline's recording, for whoever may change the
// timeline; 404 when it has none.
func (h *CollectionHandler) recordingFor(id int64, viewer *entities.Viewer) (*repositories.Recording, int) {
	timeline, status := h.readCollection(id, viewer)
	if status != 0 {
		return nil, status
	}
	if !h.mayChange(timeline, viewer) {
		return nil, http.StatusNotFound
	}
	recording, err := h.Recordings.Read(timeline.ID)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}
	if recording == nil {
		return nil, http.StatusNotFound
	}
	return recording, 0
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

		PublishWhenDone: recording.PublishWhenDone,
		Definition:      recording.Definition,
	}
}

// references reads the people and places a recording's terms name, the
// ones the viewer may see, as a custom feed's are read.
func (h *CollectionHandler) references(definition json.RawMessage, viewer *entities.Viewer) []*responses.NodeItem {
	def, err := feeds.Parse(definition)
	if err != nil {
		return nil
	}
	ids := append([]int64{}, def.Sources.Actors...)
	ids = append(ids, def.Exclude.Actors...)
	ids = append(ids, def.Filters.Authors...)
	ids = append(ids, def.Filters.Locations...)
	if len(ids) == 0 {
		return nil
	}
	visible, err := h.Srv.GraphNodeGRPC.FilterVisible(ids, viewer)
	if err != nil || len(visible) == 0 {
		return nil
	}
	req := services.NewGraphNodeRequest().BatchRead
	req.IDs = visible
	req.Viewer = viewer
	nodes, err := h.Srv.GraphNodeGRPC.BatchRead(req)
	if err != nil {
		log.Println(err)
		return nil
	}
	avatars := make([]entities.AnahitaNodeAvatarInterface, 0, len(nodes))
	for _, node := range nodes {
		avatars = append(avatars, node)
	}
	if len(avatars) > 0 {
		services.BatchPresignAvatar(h.Srv.FilesGRPC, avatars)
	}
	return (&responses.NodeResponse{}).MapNodeItems(nodes)
}

// ReadRecording is a timeline's recording, for whoever may change it.
func (h *CollectionHandler) ReadRecording(c echo.Context) error {
	recording, viewer, status := h.readRecording(c)
	if status != 0 {
		return c.NoContent(status)
	}
	response := recordingResponse(recording)
	response.References = h.references(recording.Definition, viewer)
	return c.JSON(http.StatusOK, response)
}

// RunningRecordings says which of a list's timelines are recording, with
// their runs, for the clocks on the list: of those the viewer may change,
// as a timeline's recording is theirs alone to see. One question for a
// page of timelines, where reading each one's would be one for each.
func (h *CollectionHandler) RunningRecordings(c echo.Context) error {
	req := &RunningRequest{}
	if !h.kind.Dated || !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ids := []int64{}
	for _, each := range strings.Split(req.IDs, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(each), 10, 64)
		if err != nil || id <= 0 {
			return c.NoContent(http.StatusBadRequest)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) > runningMost {
		return c.NoContent(http.StatusBadRequest)
	}
	response := RunningResponse{Recordings: []RunningRecording{}}
	if h.Recordings == nil {
		return c.JSON(http.StatusOK, response)
	}
	running, err := h.Recordings.Running(ids)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	viewer := getViewer(c)
	for _, recording := range running {
		timeline, status := h.readCollection(recording.TimelineID, viewer)
		if status != 0 || !h.mayChange(timeline, viewer) || recording.RunFrom == nil {
			continue
		}
		response.Recordings = append(response.Recordings, RunningRecording{
			ID:       recording.TimelineID,
			RunFrom:  *recording.RunFrom,
			RunUntil: *recording.RunUntil,
		})
	}
	return c.JSON(http.StatusOK, response)
}

// StartRecording is Record: a run for the timeline's days from now, or
// until its end if that comes first, gathered at once, then again at its
// times. Its whole window is read, what was posted while it was stopped
// too.
func (h *CollectionHandler) StartRecording(c echo.Context) error {
	req := &StartRecordingRequest{}
	if !h.kind.Dated || h.Recordings == nil || !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusNotFound)
	}
	if req.Generate != nil {
		return h.recordAnew(c, req.ID, req.Generate)
	}
	viewer := getViewer(c)
	recording, status := h.recordingFor(req.ID, viewer)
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
	if err := h.record(recording, now, nil); err != nil {
		log.Printf("recording timeline %d: %v", recording.TimelineID, err)
	}
	return h.answerRecording(c, recording.TimelineID)
}

// answerRecording answers with a timeline's recording as it is now.
func (h *CollectionHandler) answerRecording(c echo.Context, timelineID int64) error {
	recording, err := h.Recordings.Read(timelineID)
	if err != nil || recording == nil {
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, recordingResponse(recording))
}

// recordAnew records a timeline with new terms and times (anahita-web
// roadmap row 220, the user, 2026-12-16): one made by hand, to gather an
// event's posts as it happens, or one recorded already, to change what it
// gathers. Its terms are checked, and its window read, before anything is
// kept, so that terms that find too much change nothing. What it gathered
// before stays out if it was taken out; what is in it stays.
func (h *CollectionHandler) recordAnew(c echo.Context, id int64, generate *GenerateRequest) error {
	viewer := getViewer(c)
	timeline, status := h.readCollection(id, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if !h.mayChange(timeline, viewer) {
		return c.NoContent(http.StatusNotFound)
	}
	way := h.way(generate.Every)
	if way == "" {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{Error: ErrEveryInvalid, Description: "this server records nothing (GET /timelines/recording)"})
	}
	now := time.Now()
	if refusal := h.recordingRefusal(generate, now); refusal != nil {
		return c.JSON(http.StatusUnprocessableEntity, refusal)
	}
	if h.gatheringExceeded(viewer) {
		return c.NoContent(http.StatusTooManyRequests)
	}
	found := h.gather(generate, viewer, timeline.OwnerID, now)
	if found.status != 0 {
		if found.refusal != nil {
			return c.JSON(found.status, found.refusal)
		}
		return c.NoContent(found.status)
	}
	if found.tooMany {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
			Error:       ErrTooManyPosts,
			Description: "more than a timeline holds: the terms or the times are to be narrowed",
		})
	}

	before, err := h.Recordings.Read(timeline.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	start, _ := time.Parse(time.RFC3339, generate.Start)
	var end *time.Time
	if generate.End != "" {
		if until, err := time.Parse(time.RFC3339, generate.End); err == nil {
			end = &until
		}
	}
	recording := &repositories.Recording{
		TimelineID: timeline.ID,
		MakerID:    viewer.ID,
		Definition: generate.Definition,
		Start:      start,
		End:        end,
		Days:       h.Config.GetRecordingDays(),
		Every:      way,
		Gathered:   []int64{},
		// A published timeline has nothing left to publish.
		PublishWhenDone: generate.PublishWhenDone && timeline.Draft,
	}
	if before != nil {
		recording.Gathered = before.Gathered
	}
	// A run from now: for its days, or, gathered once, ending now.
	until := now
	if generate.Days > 0 {
		recording.Days = generate.Days
		until = runUntil(now, generate.Days, end)
	} else {
		recording.PublishWhenDone = false
	}
	recording.RunFrom, recording.RunUntil, recording.NextAt = &now, &until, &now
	if before != nil {
		if err := h.Recordings.Delete(timeline.ID); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	if err := h.Recordings.Add(recording); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if err := h.record(recording, now, found); err != nil {
		log.Printf("recording timeline %d: %v", recording.TimelineID, err)
	}
	return h.answerRecording(c, timeline.ID)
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
		if err := h.record(recording, now, nil); err != nil {
			log.Printf("recording timeline %d: %v", recording.TimelineID, err)
		}
	}
}

// record gathers one recording: what its terms find that was never put in
// goes in, and it waits for its next gathering, or stops. What its terms
// found is given when it was read already; nil, it is read.
func (h *CollectionHandler) record(recording *repositories.Recording, now time.Time, found *gathered) error {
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
	if found == nil {
		found = h.gather(window, viewer, timeline.OwnerID, now)
	}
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
		if err := stop("it holds a timeline's posts"); err != nil {
			return err
		}
		h.publishWhenDone(recording, viewer)
		return nil
	}
	if !now.Before(*recording.RunUntil) {
		if err := h.Recordings.Gathered(recording.TimelineID, gathered, now); err != nil {
			return err
		}
		why := "its days are up"
		if recording.RunFrom != nil && !recording.RunUntil.After(*recording.RunFrom) {
			why = "its window gathered once"
		}
		if err := stop(why); err != nil {
			return err
		}
		h.publishWhenDone(recording, viewer)
		return nil
	}
	return h.Recordings.Gathered(recording.TimelineID, gathered, nextGathering(recording.Every, now, *recording.RunUntil))
}

// publishWhenDone publishes a recorded timeline's draft at the end of a
// run that ended by itself, where its maker asked for that and it is a
// draft still, theirs: not one published by hand meanwhile. Nobody is
// there to be told when it cannot be: it stays a draft, for Publish.
func (h *CollectionHandler) publishWhenDone(recording *repositories.Recording, viewer *entities.Viewer) {
	if !recording.PublishWhenDone {
		return
	}
	timeline, status := h.editableCollection(recording.TimelineID, viewer)
	if status != 0 || !timeline.Draft || timeline.CreatedBy != viewer.ID {
		return
	}
	if _, err := h.publishDraft(timeline, viewer); err != nil {
		log.Printf("recording timeline %d: not published: %v", recording.TimelineID, err)
		return
	}
	log.Printf("recording timeline %d: published, as its maker asked", recording.TimelineID)
}
