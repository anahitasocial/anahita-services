package moderation

import (
	"testing"
	"time"
)

// The five decisions that can be appealed, and not removal as spam, nor
// anything an administrator undoes.
func TestAppealable(t *testing.T) {
	for _, action := range []string{PostDeleted, WarningSet, ProfileDisabled, ProfileDeleted, ProfileArchived} {
		if !Appealable(action) {
			t.Errorf("%s: not appealable", action)
		}
		if KindOf(action) == "" {
			t.Errorf("%s: no kind", action)
		}
	}
	for _, action := range []string{RemovedAsSpam, PurgeRequested, ProfileEnabled, WarningRemoved, ProfileRestored, ""} {
		if Appealable(action) {
			t.Errorf("%s: appealable", action)
		}
	}
}

// The reason and the rule are read back from the details, and nothing else.
func TestWhyOf(t *testing.T) {
	why := WhyOf(`{"reason":"Spam links","rule":"Be kind","warning":"spoiler"}`)
	if why.Reason != "Spam links" || why.Rule != "Be kind" {
		t.Errorf("got %+v", why)
	}
	for _, details := range []string{"", "{", `{"count":3}`} {
		if why := WhyOf(details); why.Reason != "" || why.Rule != "" {
			t.Errorf("%q: got %+v", details, why)
		}
	}
}

// The five, in order, for a query's IN.
func TestAppealableActions(t *testing.T) {
	got := AppealableActions()
	want := []string{PostDeleted, ProfileArchived, ProfileDeleted, ProfileDisabled, WarningSet}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// APPEAL_DAYS after the decision, 20 unless said.
func TestAppealEndsAt(t *testing.T) {
	decided := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t.Setenv("APPEAL_DAYS", "")
	if got := AppealEndsAt(decided); !got.Equal(decided.AddDate(0, 0, 20)) {
		t.Errorf("default: got %v", got)
	}
	t.Setenv("APPEAL_DAYS", "3")
	if got := AppealEndsAt(decided); !got.Equal(decided.AddDate(0, 0, 3)) {
		t.Errorf("3: got %v", got)
	}
}
