package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"abusereport/constants"
	"abusereport/data/entities"
	"abusereport/requests"

	"anahita-libs/ratelimit"
	"anahita-libs/servicecalls"
)

type internalHandler struct {
	*Env
}

var serverReportLimit = ratelimit.Limit{Max: constants.ServerReportsPerHour, Window: time.Hour}

// Routes are what the installation's own services ask of this one, on
// servicecalls.Port, which the gateway never routes: a report another
// server sent, about something here (roadmap row 177), from
// activitypub-service, which has checked who sent it; and an appeal made at
// sign-in (anahita-web row 158), from auth-service, which has checked the
// password or the code.
func (h *internalHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+servicecalls.AbuseReportsPath, h.addFromServer)
	mux.HandleFunc("POST "+servicecalls.AppealsPath, h.addAppeal)
	return mux
}

// addAppeal files an appeal made on the sign-in page by somebody who cannot
// sign in: their account disabled, or deleted, by an administrator. The
// same rules as an appeal made signed in (appealsHandler.file).
//
//	200  filed, { id }: the appeal
//	400  no decision, nobody, or words too long or none
//	404  not a decision about them, or one that cannot be appealed
//	409  appealed already
//	410  the time to appeal is over
func (h *internalHandler) addAppeal(w http.ResponseWriter, r *http.Request) {
	var sent servicecalls.Appeal
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&sent); err != nil {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	text := strings.TrimSpace(sent.Text)
	if sent.LogID <= 0 || sent.PersonID <= 0 || text == "" ||
		utf8.RuneCountInString(text) > constants.AppealTextMaxLength {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}

	id, status, reason := (&appealsHandler{h.Env}).file(sent.PersonID,
		&requests.AppealAdd{LogID: sent.LogID, Text: text})
	switch status {
	case http.StatusCreated:
		servicecalls.Answer(w, http.StatusOK, id, "")
	case http.StatusBadRequest:
		// appeal_closed: the one 400 file answers. Gone, on this port,
		// where 400 is a call that makes no sense.
		servicecalls.Answer(w, http.StatusGone, 0, reason)
	case http.StatusNotFound:
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
	default:
		servicecalls.Answer(w, status, 0, reason)
	}
}

// addFromServer adds a report from another server, as a person's is added:
// it opens the thing's case, or joins its open one. The server is the
// reporter, one report from it in each case; another about the same thing
// takes its place. Answered with the case.
//
//	200  added, { id }: the case
//	400  no thing, or no server
//	404  nothing here by that id
//	429  that server has sent its 20 this hour
func (h *internalHandler) addFromServer(w http.ResponseWriter, r *http.Request) {
	var sent servicecalls.ServerReport
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&sent); err != nil {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	server := strings.ToLower(strings.TrimSpace(sent.Server))
	if sent.TargetID <= 0 || server == "" || len(server) > 255 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}

	if ratelimit.Exceeded(h.Limiter, constants.RateLimitScopeServer, server, serverReportLimit) {
		servicecalls.Answer(w, http.StatusTooManyRequests, 0, "too_many")
		return
	}

	// Only what is this server's own: another server's is not ours to
	// decide, and a report of it here would be a report to nobody.
	node, err := h.Srv.GraphNodeGRPC.Read(sent.TargetID)
	if err != nil || node == nil || node.ID == 0 || node.IsRemote() {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}

	caseID, _, err := h.Repos.Cases.AddReport(
		entities.Case{TargetID: node.ID, TargetType: node.Type, TargetOwnerID: responsibleFor(node)},
		entities.Report{
			ReporterServer: server,
			ReasonKey:      constants.ReasonFromServer,
			Details:        cut(strings.TrimSpace(sent.Content), constants.DetailsMaxLength),
		},
	)
	if err != nil {
		log.Println("abuse report: could not store a report from", server, ":", err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	log.Printf("abuse report: %s reported %d, case %d", server, node.ID, caseID)
	servicecalls.Answer(w, http.StatusOK, caseID, "")
}

// cut keeps the first max characters of text, never half of one.
func cut(text string, max int) string {
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max])
}
