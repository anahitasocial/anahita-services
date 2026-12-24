package moderation

import "testing"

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
