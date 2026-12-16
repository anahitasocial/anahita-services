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

// Recording a timeline (anahita-web roadmap row 206): an auto-generated
// timeline whose end is still to come is gathered again, every hour or
// every day as its maker picked, until its end. Each time its whole span is
// read again, as its maker may see it, and what was never gathered into it
// is put in: a post that came late from another server gets in, and one its
// maker took out stays out. It stops at its end, when it holds a timeline's
// 100 posts, when its terms find more than that, and when its maker stops
// it. How often it may be gathered, and how far ahead its end may be, are
// the server's to say (CURATION_RECORDING_EVERY, CURATION_RECORDING_DAYS).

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
	// How far ahead its end may be, in days.
	Days int `json:"days"`
}

// RecordingRequest names a timeline.
type RecordingRequest struct {
	// The timeline's id.
	ID int64 `param:"id" validate:"required,numeric"`
}

// RecordingResponse is a timeline's recording, for its maker.
type RecordingResponse struct {
	Every string    `json:"every"`
	End   time.Time `json:"end"`
	// When it is next gathered.
	Next time.Time `json:"next"`
}

// recordingRefusal says why a generated timeline cannot be recorded as
// asked, or nil.
func (h *CollectionHandler) recordingRefusal(req *GenerateRequest, now time.Time) *responses.Refusal {
	if req.Every == "" {
		return nil
	}
	if h.Recordings == nil || !slices.Contains(h.Config.GetRecordingEvery(), req.Every) {
		return &responses.Refusal{Error: ErrEveryInvalid, Description: "not a way of recording this server allows (GET /timelines/recording)"}
	}
	end, err := time.Parse(time.RFC3339, req.End)
	if err != nil || !end.After(now) {
		return &responses.Refusal{Error: ErrEveryInvalid, Description: "a recording's end is still to come"}
	}
	if end.After(now.AddDate(0, 0, h.Config.GetRecordingDays())) {
		return &responses.Refusal{Error: ErrRecordingTooLong, Description: "a recording's end is at most as many days ahead as this server allows (GET /timelines/recording)"}
	}
	return nil
}

// startRecording keeps a generated timeline to be gathered again.
func (h *CollectionHandler) startRecording(timeline *entities.AnahitaNode, req *GenerateRequest, found []*entities.AnahitaNode, viewer *entities.Viewer, now time.Time) error {
	start, _ := time.Parse(time.RFC3339, req.Start)
	end, _ := time.Parse(time.RFC3339, req.End)
	gathered := make([]int64, 0, len(found))
	for _, post := range found {
		gathered = append(gathered, post.ID)
	}
	return h.Recordings.Add(&repositories.Recording{
		TimelineID: timeline.ID,
		MakerID:    viewer.ID,
		Definition: req.Definition,
		Start:      start,
		End:        end,
		Every:      req.Every,
		NextAt:     nextGathering(req.Every, now, end),
		Gathered:   gathered,
	})
}

// nextGathering is when a recording is next gathered: after its wait, or
// at its end, whichever comes first, so that its last hour is gathered too.
func nextGathering(way string, now, end time.Time) time.Time {
	next := now.Add(every[way])
	if next.After(end) {
		return end
	}
	return next
}

// GetRecordingLimits says what the server allows a recording.
func (h *CollectionHandler) GetRecordingLimits(c echo.Context) error {
	if !h.kind.Dated {
		return c.NoContent(http.StatusNotFound)
	}
	limits := RecordingLimits{Every: []string{}, Days: h.Config.GetRecordingDays()}
	if h.Recordings != nil {
		limits.Every = h.Config.GetRecordingEvery()
	}
	return c.JSON(http.StatusOK, limits)
}

// readRecording is a timeline's recording, for whoever may change the
// timeline; 404 when there is none.
func (h *CollectionHandler) readRecording(c echo.Context) (*repositories.Recording, int) {
	req := &RecordingRequest{}
	if !h.kind.Dated || h.Recordings == nil || !an_handlers.Bound(c, req) {
		return nil, http.StatusNotFound
	}
	viewer := getViewer(c)
	timeline, status := h.readCollection(req.ID, viewer)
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

// ReadRecording is a timeline's recording, for whoever may change it.
func (h *CollectionHandler) ReadRecording(c echo.Context) error {
	recording, status := h.readRecording(c)
	if status != 0 {
		return c.NoContent(status)
	}
	return c.JSON(http.StatusOK, RecordingResponse{Every: recording.Every, End: recording.End, Next: recording.NextAt})
}

// DeleteRecording stops a timeline's recording: what it gathered stays.
func (h *CollectionHandler) DeleteRecording(c echo.Context) error {
	recording, status := h.readRecording(c)
	if status != 0 {
		return c.NoContent(status)
	}
	if err := h.Recordings.Delete(recording.TimelineID); err != nil {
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
	// Why it stops is logged: nobody is there to be told.
	stop := func(why string) error {
		log.Printf("recording timeline %d: stopped, %s", recording.TimelineID, why)
		return h.Recordings.Delete(recording.TimelineID)
	}

	timeline, err := h.Srv.GraphNodeGRPC.Read(recording.TimelineID)
	if err != nil || timeline == nil || timeline.ID == 0 || timeline.DeletedAt != nil {
		return stop("the timeline is gone")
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

	found := h.gather(&GenerateRequest{
		Definition: recording.Definition,
		Start:      recording.Start.UTC().Format(time.RFC3339),
		End:        recording.End.UTC().Format(time.RFC3339),
	}, viewer, now)
	if found.refusal != nil || found.tooMany {
		// Terms no longer allowed, or finding more than a timeline holds:
		// it keeps what it has.
		return stop("its terms find too many, or are refused")
	}
	if found.status != 0 {
		// Tried again at its next time.
		return h.Recordings.Gathered(recording.TimelineID, recording.Gathered, nextGathering(recording.Every, now, recording.End))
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

	if full || !now.Before(recording.End) {
		return stop("full, or at its end")
	}
	return h.Recordings.Gathered(recording.TimelineID, gathered, nextGathering(recording.Every, now, recording.End))
}
