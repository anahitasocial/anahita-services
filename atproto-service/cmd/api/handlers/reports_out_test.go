package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"anahita-libs/servicecalls"
	"atproto/bsky"
)

func (w *writing) report(body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, servicecalls.ReportsPath, strings.NewReader(body))
	rec := httptest.NewRecorder()
	w.h.InternalRoutes().ServeHTTP(rec, req)
	return rec
}

func reportBody(target, reporter int64, reason string) string {
	raw, _ := json.Marshal(servicecalls.Report{TargetID: target, ReporterID: reporter, Content: "Spam. Three times today.", AtprotoReason: reason})
	return string(raw)
}

// A post from Bluesky is reported as Ana, from her own account, through
// her server, to Bluesky's moderation service: the post as it is, by its
// hash, and the reason in Bluesky's words.
func TestAReportGoesToBlueskyAsTheReporter(t *testing.T) {
	w, post := writingWorld(t)
	w.connect()

	rec := w.report(reportBody(post.ID, anaID, "com.atproto.moderation.defs#reasonSpam"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "bsky.app") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if len(w.writer.reports) != 1 || w.writer.reportTo != bsky.ModerationService {
		t.Fatalf("reports %+v to %s", w.writer.reports, w.writer.reportTo)
	}
	got := w.writer.reports[0]
	subject, _ := got.Subject.(map[string]string)
	if got.ReasonType != "com.atproto.moderation.defs#reasonSpam" || got.Reason != "Spam. Three times today." ||
		subject["$type"] != "com.atproto.repo.strongRef" || subject["uri"] != post.URI || subject["cid"] == "" {
		t.Errorf("report %+v", got)
	}

	// The profile, by its account; a reason with no Bluesky name is "other".
	alice := w.keptAt(bsky.ActorURI(aliceDID))
	w.report(reportBody(alice.ID, anaID, ""))
	got = w.writer.reports[1]
	subject, _ = got.Subject.(map[string]string)
	if got.ReasonType != reasonOther || subject["$type"] != "com.atproto.admin.defs#repoRef" || subject["did"] != aliceDID {
		t.Errorf("report %+v", got)
	}
}

// Without a connected account, or of anything not from Bluesky, nothing is
// sent.
func TestOnlyWithAnAccountAndOnlyWhatIsFromBluesky(t *testing.T) {
	w, post := writingWorld(t)
	if rec := w.report(reportBody(post.ID, anaID, "")); rec.Code != http.StatusNotFound {
		t.Errorf("no account: %d", rec.Code)
	}
	w.connect()
	if rec := w.report(reportBody(anaID, anaID, "")); rec.Code != http.StatusNotFound {
		t.Errorf("somebody here: %d", rec.Code)
	}
	if len(w.writer.reports) != 0 {
		t.Errorf("reports %+v", w.writer.reports)
	}
}
