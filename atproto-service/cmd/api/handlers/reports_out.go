package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"anahita-libs/servicecalls"
	"atproto/bsky"
	"atproto/data/repositories"
)

// reportedOn is where a report sent to Bluesky is said to have gone.
const reportedOn = "bsky.app"

// reportMaxReason is the most of the reporter's words Bluesky takes, in
// characters (com.atproto.moderation.createReport: 2,000 graphemes).
const reportMaxReason = 2000

// The reason Bluesky is given when the reason chosen here has none of its
// own, and for one of this server's rules, which are not Bluesky's.
const reasonOther = "com.atproto.moderation.defs#reasonOther"

// internalReport sends a report on to Bluesky (roadmap row 177), as
// Bluesky has reports made: by the reporter, from their own connected
// account, through their account's server, to Bluesky's moderation
// service. Bluesky's moderators see who it is from; the dialog that offers
// it says so. Answered with bsky.app.
//
// Only a profile or a post from Bluesky, and only for somebody whose
// Bluesky account is connected and working: anything else is not found.
func (h *Handlers) internalReport(w http.ResponseWriter, r *http.Request) {
	// Nothing leaves a server that does not write to Bluesky.
	if !h.canWrite() {
		servicecalls.Answer(w, http.StatusConflict, 0, errConnectOff)
		return
	}
	var report servicecalls.Report
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&report); err != nil ||
		report.TargetID <= 0 || report.ReporterID <= 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, errLookupQuery)
		return
	}

	account, err := h.Accounts.Read(report.ReporterID)
	if err != nil {
		log.Println("report out: the account of", report.ReporterID, ":", err)
		servicecalls.Answer(w, http.StatusBadGateway, 0, errLookupFailed)
		return
	}
	if account == nil || account.BrokenAt != nil || account.PDS == "" {
		servicecalls.Answer(w, http.StatusNotFound, 0, errLookupNobody)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*bsky.Timeout)
	defer cancel()

	subject, err := h.reportSubject(ctx, report.TargetID)
	if err != nil {
		log.Println("report out:", report.TargetID, ":", err)
		servicecalls.Answer(w, http.StatusBadGateway, 0, errLookupFailed)
		return
	}
	if subject == nil {
		servicecalls.Answer(w, http.StatusNotFound, 0, errLookupNobody)
		return
	}

	reason := report.AtprotoReason
	if reason == "" {
		reason = reasonOther
	}
	sent := bsky.Report{ReasonType: reason, Reason: cutTo(strings.TrimSpace(report.Content), reportMaxReason), Subject: subject}
	if err := h.reportAs(ctx, account, sent); err != nil {
		log.Printf("report out: of %d, as %d: %v", report.TargetID, report.ReporterID, err)
		servicecalls.Answer(w, http.StatusBadGateway, 0, errLookupFailed)
		return
	}
	servicecalls.AnswerSent(w, reportedOn)
}

// reportSubject is what a report of a node names on Bluesky: the account,
// or the post as it is now, with its hash. Nil when it is not from
// Bluesky.
func (h *Handlers) reportSubject(ctx context.Context, targetID int64) (any, error) {
	node, err := h.Nodes.Read(targetID)
	if err != nil || node == nil || node.ID == 0 {
		return nil, err
	}
	if _, _, ok := bsky.ParsePostURI(node.URI); ok {
		post, _, err := h.Writer.RefOf(ctx, node.URI)
		if errors.Is(err, bsky.ErrNobody) {
			return nil, nil
		}
		if err != nil || post == nil || post.CID == "" {
			return nil, err
		}
		return bsky.PostSubject(post), nil
	}
	if did := strings.TrimPrefix(node.URI, "at://"); node.IsActor() && did != node.URI && bsky.ValidDID(did) {
		return bsky.RepoSubject(did), nil
	}
	return nil, nil
}

// reportAs makes the report as the account, with a new short token when
// the one held has run out.
func (h *Handlers) reportAs(ctx context.Context, account *repositories.Account, report bsky.Report) error {
	token, err := h.token(ctx, account, false)
	if err != nil {
		return err
	}
	err = h.Writer.CreateReport(ctx, account.PDS, token, bsky.ModerationService, report)
	if errors.Is(err, bsky.ErrExpired) || errors.Is(err, bsky.ErrDenied) {
		if token, err = h.token(ctx, account, true); err != nil {
			return err
		}
		err = h.Writer.CreateReport(ctx, account.PDS, token, bsky.ModerationService, report)
	}
	return err
}

// cutTo keeps the first max characters of text, never half of one.
func cutTo(text string, max int) string {
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max])
}
