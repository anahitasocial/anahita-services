package handlers

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"abusereport/constants"
	"abusereport/data/entities"
	"abusereport/data/repositories"
	"abusereport/requests"
	"abusereport/responses"

	libs_constants "anahita-libs/constants"
	libs_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/moderation"
	libs_responses "anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

// appealsHandler is the appeals of the administrators' decisions (roadmap
// row 158 of anahita-web): the decisions about somebody, an appeal of one,
// and the administrators' answer.
type appealsHandler struct {
	*Env
}

// page reads start and limit, 20 unless asked and 100 at most.
func page(c echo.Context) (limit, offset uint64) {
	limit, _ = strconv.ParseUint(c.QueryParam("limit"), 10, 64)
	offset, _ = strconv.ParseUint(c.QueryParam("start"), 10, 64)
	if limit == 0 {
		limit = constants.DefaultBrowseLimit
	}
	if limit > constants.MaxBrowseLimit {
		limit = constants.MaxBrowseLimit
	}
	return limit, offset
}

// isProfile is whether a decision is about a group, an event or a channel:
// one its admins see and appeal, not the person who made it.
func isProfile(targetType string) bool {
	return strings.HasPrefix(targetType, libs_constants.NodeActorPrefixEntityType) &&
		targetType != libs_constants.NodeActorPersonEntityType
}

// administered are those of the given profiles the viewer is an admin of.
func (h *appealsHandler) administered(viewerID int64, profileIDs []int64) []int64 {
	if len(profileIDs) == 0 || h.Srv == nil || h.Srv.SocialgraphGRPC == nil {
		return nil
	}
	relations, err := h.Srv.SocialgraphGRPC.Browse(profileIDs, viewerID)
	if err != nil {
		log.Println("appeals: whose admin:", err)
		return nil
	}
	var ids []int64
	for _, id := range profileIDs {
		if rel := relations[id]; rel != nil && rel.HasAdmin {
			ids = append(ids, id)
		}
	}
	return ids
}

// concerns is whether a decision is the viewer's to see and appeal: about
// them, or about a group, an event or a channel they administer.
func (h *appealsHandler) concerns(viewerID int64, d *entities.Decision) bool {
	if isProfile(d.TargetType) {
		return len(h.administered(viewerID, []int64{d.TargetID})) == 1
	}
	return d.SubjectID == viewerID
}

// Decisions are the decisions about the viewer, and about the groups,
// events and channels they administer, newest first.
//
//	GET /abuse-reports/decisions?profile_id=&start=0&limit=20
func (h *appealsHandler) Decisions(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.CanReport(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	limit, offset := page(c)

	personID := viewer.ID
	var profiles []int64
	if raw := c.QueryParam("profile_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return c.NoContent(http.StatusBadRequest)
		}
		if len(h.administered(viewer.ID, []int64{id})) == 0 {
			return c.NoContent(http.StatusForbidden)
		}
		personID, profiles = 0, []int64{id}
	} else {
		decided, err := h.Repos.Appeals.DecidedProfiles()
		if err != nil {
			log.Println("appeals: decided profiles:", err)
			return c.NoContent(http.StatusInternalServerError)
		}
		profiles = h.administered(viewer.ID, decided)
	}

	list, total, err := h.Repos.Appeals.Decisions(personID, profiles, limit, offset)
	if err != nil {
		log.Println("appeals: decisions:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	ids := make([]int64, 0, len(list))
	for _, d := range list {
		ids = append(ids, d.TargetID)
	}
	mapper := &responses.Mapper{Nodes: h.readNodes(ids)}
	now := time.Now()
	items := make([]responses.Decision, 0, len(list))
	for _, d := range list {
		items = append(items, mapper.Decision(d, now))
	}

	return c.JSON(http.StatusOK, libs_responses.List[responses.Decision]{
		Data:       items,
		Pagination: libs_responses.Pagination{Limit: limit, Offset: offset, Total: total},
	})
}

// Add appeals a decision.
//
//	POST /abuse-reports/appeals   { log_id, text }
//
//	201  appealed
//	400  appeal_closed
//	404  no such decision, one that cannot be appealed, or not the viewer's
//	409  appealed already
func (h *appealsHandler) Add(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.CanReport(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}

	req := &requests.AppealAdd{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	req.Text = strings.TrimSpace(req.Text)
	if err := c.Validate(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	return h.appeal(c, viewer.ID, req)
}

// appeal files an appeal for a person, once they are known: signed in, or
// at sign-in to an account they cannot use (internal.go).
func (h *appealsHandler) appeal(c echo.Context, personID int64, req *requests.AppealAdd) error {
	id, status, reason := h.file(personID, req)
	switch {
	case status == http.StatusCreated:
		return c.JSON(http.StatusCreated, responses.AppealAnswer{
			ID: id, Status: constants.AppealStatusOpen, Text: req.Text, CreatedAt: time.Now().UTC(),
		})
	case reason != "":
		return c.JSON(status, libs_responses.Refusal{Error: reason})
	default:
		return c.NoContent(status)
	}
}

// file files an appeal and answers its id and 201, or the status and the
// reason it was not: 404 for a decision that is not the person's, or
// cannot be appealed (removal as spam, say), as for one that does not
// exist; 409 appealed_already; 400 appeal_closed.
func (h *appealsHandler) file(personID int64, req *requests.AppealAdd) (int64, int, string) {
	decision, err := h.Repos.Appeals.Decision(req.LogID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, http.StatusNotFound, ""
	}
	if err != nil {
		log.Println("appeal: decision:", err)
		return 0, http.StatusInternalServerError, ""
	}
	if !h.concerns(personID, decision) {
		return 0, http.StatusNotFound, ""
	}
	if decision.Appeal != nil {
		return 0, http.StatusConflict, "appealed_already"
	}
	if !time.Now().Before(moderation.AppealEndsAt(decision.CreatedAt)) {
		return 0, http.StatusBadRequest, "appeal_closed"
	}

	id, err := h.Repos.Appeals.Add(entities.Appeal{LogID: decision.ID, PersonID: personID, Text: req.Text})
	if errors.Is(err, repositories.ErrAppealed) {
		return 0, http.StatusConflict, "appealed_already"
	}
	if err != nil {
		log.Println("appeal: add:", err)
		return 0, http.StatusInternalServerError, ""
	}

	log.Printf("appeal %d: of decision %d, by %d", id, decision.ID, personID)
	return id, http.StatusCreated, ""
}

// mayAnswer is whether an administrator may answer an appeal: one still
// open, not their own appeal, and not of their own decision while another
// administrator could.
func (h *appealsHandler) mayAnswer(viewer *libs_entities.Viewer, a *entities.Appeal, others func() int) bool {
	if a.Status != constants.AppealStatusOpen || a.PersonID == viewer.ID {
		return false
	}
	if a.Decision == nil || a.Decision.ActorID != viewer.ID {
		return true
	}
	return others() == 0
}

// otherAdministrators counts, once, the administrators besides the viewer.
func (h *appealsHandler) otherAdministrators(viewerID int64) func() int {
	count, counted := 0, false
	return func() int {
		if !counted {
			var err error
			if count, err = h.Repos.Appeals.OtherAdministrators(viewerID); err != nil {
				// Not knowing, the rule holds: somebody else answers.
				log.Println("appeals: other administrators:", err)
				count = 1
			}
			counted = true
		}
		return count
	}
}

// appealNodeIDs are the nodes an appeal shows: who appealed, what the
// decision was about, who made it and who answered.
func appealNodeIDs(list ...*entities.Appeal) []int64 {
	var ids []int64
	for _, a := range list {
		ids = append(ids, a.PersonID, a.DecidedBy)
		if a.Decision != nil {
			ids = append(ids, a.Decision.TargetID, a.Decision.ActorID)
		}
	}
	return ids
}

// Browse lists appeals of one status, newest first.
//
//	GET /abuse-reports/appeals?status=open&start=0&limit=20
func (h *appealsHandler) Browse(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.CanBrowseCases(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}

	status := c.QueryParam("status")
	if status == "" {
		status = constants.AppealStatusOpen
	}
	if !slices.Contains(constants.AppealStatuses, status) {
		return c.NoContent(http.StatusBadRequest)
	}
	limit, offset := page(c)

	list, err := h.Repos.Appeals.Browse(status, limit, offset)
	if err != nil {
		log.Println("appeals browse:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	total, err := h.Repos.Appeals.Count(status)
	if err != nil {
		log.Println("appeals browse: count:", err)
	}

	mapper := &responses.Mapper{Nodes: h.readNodes(appealNodeIDs(list...))}
	others := h.otherAdministrators(viewer.ID)
	now := time.Now()
	items := make([]responses.Appeal, 0, len(list))
	for _, a := range list {
		items = append(items, mapper.Appeal(a, now, h.mayAnswer(viewer, a, others)))
	}

	return c.JSON(http.StatusOK, libs_responses.List[responses.Appeal]{
		Data:       items,
		Pagination: libs_responses.Pagination{Limit: limit, Offset: offset, Total: total},
	})
}

func (h *appealsHandler) readAppeal(c echo.Context) (*entities.Appeal, int) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, http.StatusBadRequest
	}
	a, err := h.Repos.Appeals.Read(id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, http.StatusNotFound
	}
	if err != nil {
		log.Println("appeal read:", err)
		return nil, http.StatusInternalServerError
	}
	return a, http.StatusOK
}

// Read is one appeal, with its decision, who made it, and who appealed.
//
//	GET /abuse-reports/appeals/:id
func (h *appealsHandler) Read(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.CanBrowseCases(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	a, status := h.readAppeal(c)
	if a == nil {
		return c.NoContent(status)
	}
	mapper := &responses.Mapper{Nodes: h.readNodes(appealNodeIDs(a))}
	return c.JSON(http.StatusOK,
		mapper.Appeal(a, time.Now(), h.mayAnswer(viewer, a, h.otherAdministrators(viewer.ID))))
}

// Reject turns an appeal down; the decision stands.
//
//	POST /abuse-reports/appeals/:id/reject   { note }
//
//	204  rejected
//	403  own_decision: another administrator answers it
//	409  answered already
func (h *appealsHandler) Reject(c echo.Context) error {
	return h.answer(c, false)
}

// Accept undoes the decision, through the service that owns what it was
// about, then records the appeal accepted: one route for both, so that an
// appeal is never accepted and left undone.
//
//	POST /abuse-reports/appeals/:id/accept   { note }
//
//	204  accepted, and undone
//	403  own_decision: another administrator answers it
//	409  answered already; or gone, what it was about is no longer there
func (h *appealsHandler) Accept(c echo.Context) error {
	return h.answer(c, true)
}

func (h *appealsHandler) answer(c echo.Context, accept bool) error {
	viewer := getViewer(c)
	if err := h.Perms.CanDecideCases(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}

	req := &requests.AppealAnswer{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	req.Note = strings.TrimSpace(req.Note)
	if err := c.Validate(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	a, status := h.readAppeal(c)
	if a == nil {
		return c.NoContent(status)
	}
	if a.Status != constants.AppealStatusOpen {
		return c.JSON(http.StatusConflict, libs_responses.Refusal{Error: "answered_already"})
	}
	if a.PersonID == viewer.ID {
		return c.JSON(http.StatusForbidden, libs_responses.Refusal{Error: "own_appeal"})
	}
	if !h.mayAnswer(viewer, a, h.otherAdministrators(viewer.ID)) {
		return c.JSON(http.StatusForbidden, libs_responses.Refusal{Error: "own_decision"})
	}

	answer, action := h.Repos.Appeals.Reject, moderation.AppealRejected
	if accept {
		answer, action = h.Repos.Appeals.Accept, moderation.AppealAccepted
		undone, err := h.undo(viewer, a.Decision)
		if err != nil {
			log.Printf("appeal %d: undoing decision %d: %v", a.ID, a.LogID, err)
			return c.NoContent(http.StatusInternalServerError)
		}
		if !undone {
			return c.JSON(http.StatusConflict, libs_responses.Refusal{Error: "gone"})
		}
	}

	answered, err := answer(a.ID, viewer.ID, req.Note)
	if err != nil {
		log.Println("appeal answer:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if !answered {
		return c.JSON(http.StatusConflict, libs_responses.Refusal{Error: "answered_already"})
	}

	log.Printf("appeal %d: %s by %d", a.ID, action, viewer.ID)
	h.answered(viewer, a, action, req.Note)
	return c.NoContent(http.StatusNoContent)
}

// enabled says whether a profile is there and on: what an undone disabling
// or deletion leaves, and a purged profile is not.
func (h *appealsHandler) enabled(id int64) bool {
	profile, err := h.Srv.GraphNodeGRPC.Read(id)
	return err == nil && profile != nil && profile.ID != 0 && profile.Enabled
}

// undo undoes a decision, as the administrator accepting its appeal: false
// when what it was about is gone, and nothing can be undone. Each call is
// one that leaves what is undone already as it is, so that two
// administrators accepting at once, or an accept tried again, do no harm.
func (h *appealsHandler) undo(viewer *libs_entities.Viewer, d *entities.Decision) (bool, error) {
	if d == nil || h.Srv == nil {
		return false, nil
	}
	switch d.Action {
	case moderation.PostDeleted:
		// Shown again here; other servers were sent the Delete.
		return h.Srv.MediaGRPC.Release(d.TargetID, viewer)

	case moderation.WarningSet:
		post, err := h.Srv.MediaGRPC.Read(d.TargetID, viewer)
		if err != nil || post == nil || post.ID == 0 {
			return false, nil
		}
		if !post.WarningByModerator {
			return true, nil
		}
		post.Warning, post.WarningText, post.WarningByModerator = "", "", false
		if _, err := h.Srv.MediaGRPC.Edit(post, viewer); err != nil {
			return false, err
		}
		return true, nil

	case moderation.ProfileDisabled:
		changed, err := h.Srv.ActorsGRPC.EditEnabled(d.TargetID, true, viewer)
		if err != nil || changed {
			return changed, err
		}
		// Enabled already, or deleted since, which nothing enables.
		return h.enabled(d.TargetID), nil

	case moderation.ProfileDeleted:
		restored, err := h.Srv.ActorsGRPC.Restore(d.TargetID, viewer)
		if err != nil || restored {
			return restored, err
		}
		// Restored already, or purged.
		return h.enabled(d.TargetID), nil

	case moderation.ProfileArchived:
		return h.Srv.ActorsGRPC.Unarchive(d.TargetID, viewer)
	}
	return false, nil
}

// answered logs the answer to an appeal and tells whoever appealed.
func (h *appealsHandler) answered(viewer *libs_entities.Viewer, a *entities.Appeal, action, note string) {
	if h.Repos.ModerationLog != nil {
		h.Repos.ModerationLog.Log(moderation.Entry{
			ActorID: viewer.ID, Action: action,
			TargetType: moderation.TargetAppeal, TargetID: a.ID, TargetName: a.Decision.TargetName,
			SubjectID: a.PersonID,
			Details: map[string]any{
				"log_id": a.LogID, "decision": a.Decision.Action, "note": note,
			},
		})
	}

	if h.Publisher == nil {
		return
	}
	payload := &event.EventPayload{
		Name:             event.EventAppealAnswered,
		SourceService:    constants.ServiceName,
		SubjectID:        a.PersonID,
		SubjectType:      libs_constants.NodeActorPersonEntityType,
		ObjectID:         a.ID,
		ObjectType:       moderation.TargetAppeal,
		TargetID:         a.Decision.TargetID,
		TargetType:       a.Decision.TargetType,
		ViewerID:         viewer.ID,
		ViewerPersonType: viewer.PersonType,
		ModerationID:     a.LogID,
	}
	if err := h.Publisher.Publish(payload, payload.Name); err != nil {
		log.Println("announcing an appeal's answer:", err)
	}
}
