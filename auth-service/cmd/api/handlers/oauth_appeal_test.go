package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"auth/data/entities"
	"auth/data/repositories"

	lib_entities "anahita-libs/data/entities"
	"anahita-libs/moderation"
	"anahita-libs/servicecalls"
)

// fakeAppealsService is abuse-report-service on the internal port: one
// appeal a decision.
type fakeAppealsService struct {
	filed []servicecalls.Appeal
	err   error
	// The log, to show the appeal as filed.
	log *fakeModerationLog
}

func (f *fakeAppealsService) Add(personID, logID int64, text string) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	for _, a := range f.filed {
		if a.LogID == logID {
			return 0, servicecalls.ErrAppealed
		}
	}
	f.filed = append(f.filed, servicecalls.Appeal{LogID: logID, PersonID: personID, Text: text})
	if f.log != nil {
		for _, s := range f.log.standings {
			if s.LogID == logID {
				s.Appeal, s.AppealText = "open", text
			}
		}
	}
	return int64(len(f.filed)), nil
}

// decided adds a decision about the person to the fake log.
func (f *codeFlow) decided(logID int64, action string, at time.Time) *repositories.Standing {
	s := &repositories.Standing{
		LogID: logID, Action: action, DecidedAt: at,
		Why: lib_entities.Moderation{Rule: "Be kind", Reason: "Insults in replies."},
	}
	f.te.Log.standings = append(f.te.Log.standings, s)
	f.te.Appeals.log = f.te.Log
	return s
}

func (f *codeFlow) signInWithPassword() *answered {
	f.t.Helper()
	rec := f.post("/oauth/login", passwordForm("ada@example.com", "correct horse battery staple"), f.h.AddCredentials)
	return &answered{code: rec.Code, body: rec.Body.String()}
}

type answered struct {
	code int
	body string
}

func disabledUser(t *testing.T) *entities.User {
	user := signInUser(t, 7, "ada@example.com", "ada")
	user.Enabled = false
	return user
}

// A disabled account, by an administrator, is told so once the password is
// right, with the reason, and offered an appeal; nobody is signed in.
func TestADisabledAccountIsOfferedAnAppeal(t *testing.T) {
	f := newCodeFlow(t, disabledUser(t))
	f.decided(40, moderation.ProfileDisabled, time.Now())

	got := f.signInWithPassword()
	if got.code != http.StatusOK || !strings.Contains(got.body, "Your account is disabled") ||
		!strings.Contains(got.body, "Insults in replies.") || !strings.Contains(got.body, "/oauth/login/appeal") {
		t.Fatalf("status %d body %.400s", got.code, got.body)
	}
	if f.te.Sess.values[sessionKeyPendingAppeal] != "ada@example.com" {
		t.Error("the appeal step was not started")
	}
	if f.signedIn() {
		t.Error("a disabled account signed in")
	}

	// A wrong password is told nothing of it.
	rec := f.post("/oauth/login", passwordForm("ada@example.com", "a wrong password"), f.h.AddCredentials)
	if strings.Contains(rec.Body.String(), "account is disabled") {
		t.Error("a wrong password was told the account is disabled")
	}
}

// Disabled by no decision, or enabled since the last one, it is the same
// generic answer as a wrong password.
func TestADisabledAccountWithNoDecisionIsToldNothing(t *testing.T) {
	f := newCodeFlow(t, disabledUser(t))
	if got := f.signInWithPassword(); !strings.Contains(got.body, "Invalid email or password") {
		t.Errorf("no decision: %.300s", got.body)
	}

	f.decided(40, moderation.ProfileDisabled, time.Now().Add(-time.Hour))
	f.decided(41, moderation.ProfileEnabled, time.Now())
	if got := f.signInWithPassword(); !strings.Contains(got.body, "Invalid email or password") {
		t.Errorf("enabled since: %.300s", got.body)
	}
	if f.te.Sess.values[sessionKeyPendingAppeal] != "" {
		t.Error("an appeal was offered with no decision standing")
	}
}

// Deleted by an administrator, the owner is offered the appeal, not the
// restore form; deleted by themselves since, the restore form.
func TestAnAccountAnAdministratorDeletedIsNotRestoredBySigningIn(t *testing.T) {
	user := disabledUser(t)
	deleted := time.Now().Add(-time.Hour)
	user.DeletedAt = &deleted
	f := newCodeFlow(t, user)
	f.decided(40, moderation.ProfileDeleted, deleted)

	got := f.signInWithPassword()
	if !strings.Contains(got.body, "Your account was deleted") || !strings.Contains(got.body, "will be erased on") {
		t.Fatalf("deleted by an administrator: %.400s", got.body)
	}
	if f.te.Sess.values[sessionKeyPendingRestore] != "" {
		t.Error("the restore step was started")
	}

	// Long ago, and restored; deleted since by the owner.
	f.te.Log.standings = nil
	f.te.Sess.values[sessionKeyPendingAppeal] = ""
	f.decided(30, moderation.ProfileDeleted, deleted.AddDate(0, 0, -60))
	f.decided(31, moderation.ProfileRestored, deleted.AddDate(0, 0, -50))
	f.signInWithPassword()
	if f.te.Sess.values[sessionKeyPendingRestore] != "ada@example.com" {
		t.Error("restored since: the restore step was not started")
	}

	// An old deletion, never restored, does not stand for a newer one.
	f.te.Log.standings = nil
	f.te.Sess.values[sessionKeyPendingRestore] = ""
	f.decided(30, moderation.ProfileDeleted, deleted.AddDate(0, 0, -60))
	f.signInWithPassword()
	if f.te.Sess.values[sessionKeyPendingRestore] != "ada@example.com" {
		t.Error("an older deletion: the restore step was not started")
	}
}

// When the log cannot be read, nothing is offered: not even the restore
// form, which would undo an administrator's deletion.
func TestNothingIsOfferedWhenTheLogCannotBeRead(t *testing.T) {
	user := disabledUser(t)
	deleted := time.Now().Add(-time.Hour)
	user.DeletedAt = &deleted
	f := newCodeFlow(t, user)
	f.te.Log.broken = true

	got := f.signInWithPassword()
	if !strings.Contains(got.body, "Could not sign you in") {
		t.Fatalf("%.300s", got.body)
	}
	if f.te.Sess.values[sessionKeyPendingRestore] != "" || f.te.Sess.values[sessionKeyPendingAppeal] != "" {
		t.Error("something was offered on a guess")
	}
}

// The appeal goes to abuse-report-service, and the page shows it; the
// step is over.
func TestAppealingAtSignIn(t *testing.T) {
	f := newCodeFlow(t, disabledUser(t))
	f.decided(40, moderation.ProfileDisabled, time.Now())
	f.signInWithPassword()

	rec := f.post("/oauth/login/appeal", url.Values{"text": {strings.Repeat("a", 1001)}}, f.h.AddAppeal)
	if !strings.Contains(rec.Body.String(), "at most 1,000 characters") || len(f.te.Appeals.filed) != 0 {
		t.Fatalf("too long: %.300s", rec.Body.String())
	}

	rec = f.post("/oauth/login/appeal", url.Values{"text": {"  It was a quote from the Rocinante's log.  "}}, f.h.AddAppeal)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "The administrators will answer it") {
		t.Fatalf("appeal: %d %.400s", rec.Code, rec.Body.String())
	}
	want := servicecalls.Appeal{LogID: 40, PersonID: 7, Text: "It was a quote from the Rocinante's log."}
	if len(f.te.Appeals.filed) != 1 || f.te.Appeals.filed[0] != want {
		t.Errorf("filed %+v", f.te.Appeals.filed)
	}
	if f.te.Sess.values[sessionKeyPendingAppeal] != "" {
		t.Error("the appeal step was left open")
	}
	if f.signedIn() {
		t.Error("appealing signed somebody in")
	}

	// Signing in again shows the appeal, and no box.
	got := f.signInWithPassword()
	if !strings.Contains(got.body, "Rocinante") || strings.Contains(got.body, "<textarea") {
		t.Errorf("again: %.400s", got.body)
	}
}

// Past APPEAL_DAYS there is no box, only when it ended.
func TestNoAppealPastItsTime(t *testing.T) {
	f := newCodeFlow(t, disabledUser(t))
	f.decided(40, moderation.ProfileDisabled, time.Now().AddDate(0, 0, -21))

	got := f.signInWithPassword()
	if !strings.Contains(got.body, "The time to appeal ended") || strings.Contains(got.body, "<textarea") {
		t.Errorf("%.400s", got.body)
	}
}

// Without the password just given, there is no appeal page.
func TestTheAppealPageNeedsTheSignIn(t *testing.T) {
	f := newCodeFlow(t, disabledUser(t))
	f.decided(40, moderation.ProfileDisabled, time.Now())

	wantRedirect(t, f.get("/oauth/login/appeal", f.h.ReadAppeal), "/oauth/login")
	wantRedirect(t, f.post("/oauth/login/appeal", url.Values{"text": {"Let me in"}}, f.h.AddAppeal), "/oauth/login")
	if len(f.te.Appeals.filed) != 0 {
		t.Error("an appeal was filed with no sign-in")
	}
}

// An account an administrator disabled is sent a code, which leads to the
// same page; one disabled otherwise is not.
func TestACodeLeadsToTheAppeal(t *testing.T) {
	f := newCodeFlow(t, disabledUser(t))
	f.ask("ada@example.com")
	if len(f.te.Tokens.added) != 0 {
		t.Fatal("a code went to an account disabled by no decision")
	}

	f.decided(40, moderation.ProfileDisabled, time.Now())
	f.ask("ada@example.com")
	rec := f.submit(f.lastCode())
	if !strings.Contains(rec.Body.String(), "Your account is disabled") {
		t.Fatalf("%.400s", rec.Body.String())
	}
	if f.signedIn() {
		t.Error("a disabled account signed in with a code")
	}
}

// The password reset pages say an appeal, not a restore, waits at sign-in
// for an account the administrators deleted.
func TestTheResetPagesTellOfTheAppeal(t *testing.T) {
	user := disabledUser(t)
	deleted := time.Now().Add(-time.Hour)
	user.DeletedAt = &deleted
	f := newCodeFlow(t, user)

	data := map[string]any{}
	f.te.Env.deletionNotice(user, data)
	if data["ScheduledForDeletion"] != true || data["DeletedByAdministrators"] != nil {
		t.Errorf("deleted by its owner: %v", data)
	}

	f.decided(40, moderation.ProfileDeleted, deleted)
	data = map[string]any{}
	f.te.Env.deletionNotice(user, data)
	if data["DeletedByAdministrators"] != true || data["PurgeDate"] == "" {
		t.Errorf("deleted by the administrators: %v", data)
	}
}
