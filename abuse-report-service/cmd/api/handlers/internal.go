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
// activitypub-service, which has checked who sent it.
func (h *internalHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+servicecalls.AbuseReportsPath, h.addFromServer)
	return mux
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
