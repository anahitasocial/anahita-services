package handlers

import (
	"anahita-libs/responses"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	libs_entities "anahita-libs/data/entities"
	"moderation/constants"
	"moderation/data/entities"
	"moderation/requests"
	an_responses "moderation/responses"

	"anahita-libs/ratelimit"
	"anahita-libs/servicecalls"

	"github.com/labstack/echo/v4"
)

type reportsHandler struct {
	*Env
}

var reportLimit = ratelimit.Limit{Max: constants.ReportsPerHour, Window: time.Hour}

// Add files the viewer's report against a node.
//
//	POST /abuse-reports   { target_id, reason_key, details, rule, rule_profile_id, forward, messages }
//
// With messages, { chat_id, ids }, the target is a person, and the
// messages are theirs, picked in a chat the reporter is in: those,
// and the five before them, are copied into the report, sealed, for the
// administrators (anahita-web row 123). Refused with
// messages_not_applicable (400) for any other target or with forward, with
// messages_not_theirs (400) when they are not all the target's, and 503
// when they cannot be read or kept.
//
//	201  reported
//	200  the viewer had already reported it; their report was updated
//
// With forward, it is sent on as well, to the server of the post or
// profile, and answered with { forwarded_to }: that server, or "" when it
// could not be sent; refused with forward_not_possible (400) for anything
// that is not from another server.
//
//	400  the request is malformed, the reason does not apply to this kind
//	     of node, the reason needs an explanation, the rule is not one of
//	     the rules it is under, or it is the viewer's own
//	404  there is no such node that the viewer can see
//	429  too many reports in the last hour
//
// A node the viewer cannot see answers exactly as one that does not exist.
// Otherwise reporting would be a way to find out what is hidden.
//
// Nobody is told. The person reported never learns of the report or who made
// it, and administrators find it in their queue.
func (h *reportsHandler) Add(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.CanReport(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}

	// Counted before anything is read, so every attempt costs one, including
	// the ones that are refused below.
	if ratelimit.Exceeded(h.Limiter, constants.RateLimitScopeReport,
		strconv.FormatInt(viewer.ID, 10), reportLimit) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	req := &requests.ReportAdd{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	req.Details = strings.TrimSpace(req.Details)
	if err := c.Validate(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	// May the viewer see it? One question, for every kind of node.
	visible, err := h.Srv.GraphNodeGRPC.FilterVisible([]int64{req.TargetID}, viewer)
	if err != nil {
		log.Println("abuse report: visibility check failed:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if len(visible) == 0 {
		return c.NoContent(http.StatusNotFound)
	}

	node, err := h.Srv.GraphNodeGRPC.Read(req.TargetID)
	if err != nil || node == nil {
		return c.NoContent(http.StatusNotFound)
	}

	// Reporting yourself, or something you wrote, is not a report.
	owner := responsibleFor(node)
	if owner == viewer.ID {
		return c.JSON(http.StatusBadRequest, responses.Refusal{Error: "own_content"})
	}

	report := entities.Report{
		ReporterID: viewer.ID,
		Details:    req.Details,
		CreatedIP:  c.RealIP(),
	}
	if req.ReasonKey == constants.ReasonRule {
		// Breaking one of the rules everybody ticked: the site's, or those
		// of the group or event it was posted in (roadmap row 102, part 6).
		if refusal := h.ruleBroken(req, node); refusal != "" {
			return c.JSON(http.StatusBadRequest, responses.Refusal{Error: refusal})
		}
		report.ReasonKey = constants.ReasonRule
		report.RuleTitle = strings.TrimSpace(req.RuleTitle)
		report.RuleProfileID = req.RuleProfileID
	} else {
		reason, ok := h.Reasons.Catalogue().Find(req.ReasonKey)
		if !ok || !reason.Applies(node.Type) {
			return c.JSON(http.StatusBadRequest, responses.Refusal{Error: "reason_not_applicable"})
		}
		if reason.RequiresDetails && req.Details == "" {
			return c.JSON(http.StatusBadRequest, responses.Refusal{Error: "details_required"})
		}
		report.ReasonKey = reason.Key
	}

	// The photos this person's reports keep copies of, before: one this
	// report replaces is removed once it is made.
	var keptBefore map[string]bool
	var copied []string
	if req.Messages != nil {
		keptBefore = h.reportedPhotosOf(viewer.ID)
		sealed, paths, status, refusal := h.reportedMessages(c, req, node, viewer.ID)
		copied = paths
		if status != 0 {
			if refusal == "" {
				return c.NoContent(status)
			}
			return c.JSON(status, responses.Refusal{Error: refusal})
		}
		report.Messages = sealed
	}

	// Sent on only what can be: a post or a profile from the fediverse.
	host := ""
	if req.Forward {
		if host = h.forwardHost(node); host == "" {
			return c.JSON(http.StatusBadRequest, responses.Refusal{Error: "forward_not_possible"})
		}
	}

	caseID, created, err := h.Repos.Cases.AddReport(
		entities.Case{TargetID: node.ID, TargetType: node.Type, TargetOwnerID: owner},
		report,
	)
	if err != nil {
		log.Println("abuse report: could not store the report:", err)
		if req.Messages != nil {
			h.tidyReportedPhotos(viewer.ID, keptBefore, copied)
		}
		return c.NoContent(http.StatusInternalServerError)
	}
	if req.Messages != nil {
		h.tidyReportedPhotos(viewer.ID, keptBefore, nil)
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	// The report is kept here whatever happens there. Where it went is
	// answered, "" when it was not, or could not be, sent.
	answer := an_responses.Reported{}
	if host != "" {
		answer.ForwardedTo = h.forward(c, host, node, report, caseID, viewer.ID)
	}
	return c.JSON(status, answer)
}

// reportedMessages reads the messages a person reports from
// message-service, and seals them for the report, with where the copies
// of their photos were put; a status and a refusal when they cannot be,
// and then no copy is left.
func (h *reportsHandler) reportedMessages(c echo.Context, req *requests.ReportAdd,
	node *libs_entities.AnahitaNode, reporterID int64) (string, []string, int, string) {
	if !node.IsPerson() || node.IsRemote() || req.Forward {
		return "", nil, http.StatusBadRequest, "messages_not_applicable"
	}
	if h.Messages == nil || h.Seal == nil {
		log.Println("abuse report: messages cannot be reported: no server key (CRYPT_LOCAL_KEY) given")
		return "", nil, http.StatusServiceUnavailable, ""
	}
	excerpt, err := h.Messages.Messages(c.Request().Context(), h.Config.MessageHost, servicecalls.MessagesAsked{
		ReporterID: reporterID,
		ChatID:     req.Messages.ChatID,
		MessageIDs: req.Messages.IDs,
	})
	switch {
	case errors.Is(err, servicecalls.ErrNotFound):
		return "", nil, http.StatusNotFound, ""
	case errors.Is(err, servicecalls.ErrMixed):
		return "", nil, http.StatusBadRequest, "messages_not_theirs"
	case err != nil:
		log.Println("abuse report: could not read the messages reported:", err)
		return "", nil, http.StatusServiceUnavailable, ""
	}
	copied := copiedPhotos(excerpt.Messages)
	if excerpt.AuthorID != node.ID {
		h.deleteReportedPhotos(copied)
		return "", nil, http.StatusBadRequest, "messages_not_theirs"
	}

	plain, err := json.Marshal(excerpt.Messages)
	if err != nil {
		h.deleteReportedPhotos(copied)
		return "", nil, http.StatusInternalServerError, ""
	}
	sealed, err := h.Seal.Encrypt(string(plain))
	if err != nil {
		log.Println("abuse report: could not seal the messages reported:", err)
		h.deleteReportedPhotos(copied)
		return "", nil, http.StatusServiceUnavailable, ""
	}
	return sealed, copied, 0, ""
}

// forwardHost is the service that sends a report of a node on, or "" when
// it cannot be: only a post or a profile from another server can, from
// the fediverse (https addresses) or from Bluesky (at:// addresses).
func (h *reportsHandler) forwardHost(node *libs_entities.AnahitaNode) string {
	if (!node.IsActor() && !node.IsMedium()) || h.Elsewhere == nil {
		return ""
	}
	switch {
	case strings.HasPrefix(node.URI, "https://"):
		return h.Config.ActivityPubHost
	case strings.HasPrefix(node.URI, "at://"):
		return h.Config.ATProtoHost
	}
	return ""
}

// forward sends a report on, and records where it went. Its words are the
// reason, in English, which every server reads, then the reporter's own.
// To the fediverse, never the reporter's name. To Bluesky, as the reporter,
// from their own connected account, as Bluesky has reports made, with
// Bluesky's name for the reason; one of this server's rules is not
// Bluesky's, and goes as "other".
func (h *reportsHandler) forward(
	c echo.Context, host string, node *libs_entities.AnahitaNode,
	report entities.Report, caseID, reporterID int64,
) string {
	sent := servicecalls.Report{TargetID: node.ID, Content: h.forwardedWords(report)}
	if host == h.Config.ATProtoHost {
		sent.ReporterID = reporterID
		if found, ok := h.Reasons.Catalogue().Find(report.ReasonKey); ok {
			sent.AtprotoReason = found.AtprotoReason
		}
	}
	to, err := h.Elsewhere.SendReport(c.Request().Context(), host, sent)
	if err != nil {
		log.Printf("abuse report: could not send the report of %d on: %v", node.ID, err)
		return ""
	}
	if err := h.Repos.Cases.MarkForwarded(caseID, reporterID, "", to); err != nil {
		log.Printf("abuse report: sent the report of %d to %s, and could not record it: %v", node.ID, to, err)
	}
	return to
}

// forwardedWords is what another server is told: "Spam. Three times
// today." or "Breaks a rule: Be kind. …".
func (h *reportsHandler) forwardedWords(report entities.Report) string {
	reason := report.ReasonKey
	if report.ReasonKey == constants.ReasonRule {
		reason = "Breaks a rule: " + report.RuleTitle
	} else if found, ok := h.Reasons.Catalogue().Find(report.ReasonKey); ok {
		reason = found.LabelIn(constants.ForwardLanguage)
	}
	if report.Details == "" {
		return reason
	}
	separator := ". "
	if strings.HasSuffix(reason, ".") {
		separator = " "
	}
	return reason + separator + report.Details
}

// ruleBroken checks a report that says a rule was broken, and answers why
// it is refused, or "" when it is not. The site's rules (rule_profile_id 0)
// are taken as the reporter read them, from GET /site: this service does
// not read site.json, and a title that is not one of them only misleads the
// administrator reading it, who has the rules in front of them. A group's
// or an event's are checked: the rule must be one of theirs now, and the
// reported thing must be in it, or be it.
func (h *reportsHandler) ruleBroken(req *requests.ReportAdd, node *libs_entities.AnahitaNode) string {
	title := strings.TrimSpace(req.RuleTitle)
	if title == "" {
		return "rule_required"
	}
	if req.RuleProfileID == 0 {
		return ""
	}
	if !h.underRulesOf(node, req.RuleProfileID) {
		return "rule_not_applicable"
	}

	read, err := h.Srv.ActorsGRPC.ReadRules(req.RuleProfileID, 0)
	if err != nil {
		log.Println("abuse report: could not read the rules of", req.RuleProfileID, err)
		return "rule_not_applicable"
	}
	for _, item := range read.GetRules().GetItems() {
		if item.GetTitle() == title {
			return ""
		}
	}
	return "rule_not_applicable"
}

// underRulesOf is whether a node is under a profile's rules: the profile
// itself, something posted in it, or a reply in a thread posted in it.
func (h *reportsHandler) underRulesOf(node *libs_entities.AnahitaNode, profileID int64) bool {
	if node.ID == profileID || node.OwnerID == profileID {
		return true
	}
	if node.RootID == 0 || node.RootID == node.ID {
		return false
	}
	root, err := h.Srv.GraphNodeGRPC.Read(node.RootID)
	return err == nil && root != nil && root.OwnerID == profileID
}
