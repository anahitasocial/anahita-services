package handlers

import (
	"context"
	"strings"
	"testing"

	"anahita-libs/servicecalls"
)

// fakeReports is abuse-report-service: it keeps what it was told, and says
// too many once told so.
type fakeReports struct {
	host    string
	added   []servicecalls.ServerReport
	tooMany bool
}

func (f *fakeReports) AddServerReport(_ context.Context, host string, report servicecalls.ServerReport) (int64, error) {
	if f.tooMany {
		return 0, servicecalls.ErrTooMany
	}
	f.host = host
	f.added = append(f.added, report)
	return int64(len(f.added)), nil
}

func flagOf(content string, objects ...string) string {
	return `{"@context":"https://www.w3.org/ns/activitystreams","id":"https://mastodon.example/flags/1","type":"Flag","actor":"` +
		aliceID + `","object":["` + strings.Join(objects, `","`) + `"],"content":"` + content + `"}`
}

func flagWorld() (*inboxWorld, *fakeReports) {
	w := notesWorld()
	_ = w.h.HandleEvent(made(noteID))
	reports := &fakeReports{}
	w.h.Reports, w.h.ReportsHost = reports, "abuse-report-service"
	return w, reports
}

// A Flag naming Ana and her post reports the post, with the server's words;
// what is on another server is left to it.
func TestAFlagReportsThePostsItNamesHere(t *testing.T) {
	w, reports := flagWorld()

	rec := w.fromAlice(flagOf("Spam", anaActor, noteURL, "https://mastodon.example/notes/9"))
	if rec.Code >= 300 {
		t.Fatalf("%d", rec.Code)
	}
	if reports.host != "abuse-report-service" || len(reports.added) != 1 {
		t.Fatalf("told %q %+v", reports.host, reports.added)
	}
	if got := reports.added[0]; got.TargetID != noteID || got.Server != "mastodon.example" || got.Content != "Spam" {
		t.Errorf("told %+v", got)
	}
}

// Naming no post here, it reports the profile.
func TestAFlagOfSomebodyAloneReportsTheirProfile(t *testing.T) {
	w, reports := flagWorld()
	w.fromAlice(flagOf("Impersonation", anaActor))
	if len(reports.added) != 1 || reports.added[0].TargetID != anaID {
		t.Errorf("told %+v", reports.added)
	}
}

// Nothing here named, nothing told; and past a server's limit, the Flag is
// taken and dropped, not tried again.
func TestAFlagOfNothingHereOrTooManyIsDropped(t *testing.T) {
	w, reports := flagWorld()
	w.fromAlice(flagOf("Spam", "https://mastodon.example/users/bobbie", "https://api.example.org/ap/notes/not-a-uuid"))
	if len(reports.added) != 0 {
		t.Errorf("told %+v", reports.added)
	}

	reports.tooMany = true
	if rec := w.fromAlice(flagOf("Spam", noteURL)); rec.Code >= 300 {
		t.Errorf("too many: %d, which the sender would try again", rec.Code)
	}
}

// An object is an address, a thing with an id, or a list of either.
func TestAFlagsObjectIsReadInEveryShape(t *testing.T) {
	for raw, want := range map[string]int{
		`"https://a.example/1"`:                                  1,
		`{"id":"https://a.example/1"}`:                           1,
		`["https://a.example/1",{"id":"https://a.example/2"},7]`: 2,
		`null`: 0,
	} {
		if got := addressesIn([]byte(raw)); len(got) != want {
			t.Errorf("%s: %v", raw, got)
		}
	}
}
