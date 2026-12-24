package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"abusereport/constants"

	"anahita-libs/moderation"
	"anahita-libs/servicecalls"
)

func (f *fixture) fromServer(target int64, server, content string) *httptest.ResponseRecorder {
	f.t.Helper()
	body, _ := json.Marshal(servicecalls.ServerReport{TargetID: target, Server: server, Content: content})
	req := httptest.NewRequest(http.MethodPost, servicecalls.AbuseReportsPath, strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	f.h.Internal.Routes().ServeHTTP(rec, req)
	return rec
}

// A report from another server opens the thing's case, as a person's does,
// with the server where the person would be, and its words.
func TestAReportFromAnotherServerOpensACase(t *testing.T) {
	f := newFixture(t)

	rec := f.fromServer(noteID, "Tycho.example", "Spam")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var found servicecalls.Found
	_ = json.Unmarshal(rec.Body.Bytes(), &found)
	reports := f.cases.reports[found.ID]
	if len(reports) != 1 {
		t.Fatalf("case %d has %d reports", found.ID, len(reports))
	}
	got := reports[0]
	if got.ReporterID != 0 || got.ReporterServer != "tycho.example" ||
		got.ReasonKey != constants.ReasonFromServer || got.Details != "Spam" {
		t.Errorf("report %+v", got)
	}
	if c := f.cases.cases[found.ID]; c.TargetOwnerID != adaID {
		t.Errorf("the case is about %d's", c.TargetOwnerID)
	}

	// The same server again is the same report; a person's joins it.
	f.fromServer(noteID, "tycho.example", "Spam, still")
	wantStatus(t, f.report(member(graceID), noteID, "spam", ""), http.StatusCreated)
	if reports := f.cases.reports[found.ID]; len(reports) != 2 || reports[0].Details != "Spam, still" {
		t.Errorf("reports %+v", reports)
	}
}

// Only what is here, and only so many from one server.
func TestAServerReportsOnlyWhatIsHereAndNotWithoutEnd(t *testing.T) {
	f := newFixture(t)
	f.graph.nodes[noteID].URI = "https://tycho.example/notes/1"
	if rec := f.fromServer(noteID, "tycho.example", ""); rec.Code != http.StatusNotFound {
		t.Errorf("from elsewhere: %d", rec.Code)
	}
	if rec := f.fromServer(999, "tycho.example", ""); rec.Code != http.StatusNotFound {
		t.Errorf("nothing: %d", rec.Code)
	}
	if rec := f.fromServer(adaID, "", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("no server: %d", rec.Code)
	}

	for i := 0; i < constants.ServerReportsPerHour; i++ {
		f.fromServer(adaID, "ceres.example", fmt.Sprint(i))
	}
	if rec := f.fromServer(adaID, "ceres.example", "again"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("past the limit: %d", rec.Code)
	}
	if rec := f.fromServer(adaID, "eros.example", ""); rec.Code != http.StatusOK {
		t.Errorf("another server: %d", rec.Code)
	}
}

// The words are cut at the length a person may write.
func TestAServerReportsWordsAreCut(t *testing.T) {
	f := newFixture(t)
	rec := f.fromServer(noteID, "tycho.example", strings.Repeat("é", constants.DetailsMaxLength+50))
	var found servicecalls.Found
	_ = json.Unmarshal(rec.Body.Bytes(), &found)
	if got := []rune(f.cases.reports[found.ID][0].Details); len(got) != constants.DetailsMaxLength {
		t.Errorf("%d characters kept", len(got))
	}
}

func (f *fixture) appealAtSignIn(logID, personID int64, text string) int {
	f.t.Helper()
	body, _ := json.Marshal(servicecalls.Appeal{LogID: logID, PersonID: personID, Text: text})
	req := httptest.NewRequest(http.MethodPost, servicecalls.AppealsPath, strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	f.h.Internal.Routes().ServeHTTP(rec, req)
	return rec.Code
}

// An appeal made at sign-in keeps the rules of one made signed in, each
// answered with a status of its own on this port.
func TestAnAppealAtSignIn(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	f.appeals.decide(1, moderatorID, moderation.ProfileDisabled, person, adaID, adaID, now)
	f.appeals.decide(2, moderatorID, moderation.ProfileDeleted, person, adaID, adaID, now.AddDate(0, 0, -21))
	f.appeals.decide(3, moderatorID, moderation.RemovedAsSpam, person, adaID, adaID, now)

	for name, c := range map[string]struct {
		logID, personID int64
		text            string
		want            int
	}{
		"somebody else":    {1, graceID, "Not mine", http.StatusNotFound},
		"removal as spam":  {3, adaID, "Not spam", http.StatusNotFound},
		"past APPEAL_DAYS": {2, adaID, "Too late?", http.StatusGone},
		"no words":         {1, adaID, "  ", http.StatusBadRequest},
		"too long":         {1, adaID, strings.Repeat("a", 1001), http.StatusBadRequest},
		"nobody":           {1, 0, "Who?", http.StatusBadRequest},
	} {
		if got := f.appealAtSignIn(c.logID, c.personID, c.text); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}

	if got := f.appealAtSignIn(1, adaID, "I was not spamming."); got != http.StatusOK {
		t.Fatalf("appeal: %d", got)
	}
	if got := f.appealAtSignIn(1, adaID, "Again"); got != http.StatusConflict {
		t.Errorf("twice: %d", got)
	}
}
