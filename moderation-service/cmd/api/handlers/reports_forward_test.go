package handlers

import (
	"context"
	"encoding/json"

	"net/http"
	"testing"

	"anahita-libs/servicecalls"
)

// fakeElsewhere is the services that send a report on: it keeps what it
// was asked, and answers with a server or fails.
type fakeElsewhere struct {
	host string
	sent []servicecalls.Report
	fail bool
}

func (f *fakeElsewhere) SendReport(_ context.Context, host string, report servicecalls.Report) (string, error) {
	if f.fail {
		return "", servicecalls.ErrFailed
	}
	f.host = host
	f.sent = append(f.sent, report)
	return "mastodon.example", nil
}

const remoteNoteID = int64(700)

// forwardFixture has a post from the fediverse, by Holden there.
func forwardFixture(t *testing.T) (*fixture, *fakeElsewhere) {
	f := newFixture(t)
	holden := node(701, "node.actor.person-service.person.v1", "Holden", 0)
	holden.URI = "https://mastodon.example/users/holden"
	post := node(remoteNoteID, "node.medium.text-service.note.v1", "Remember the Cant", 701)
	post.URI = "https://mastodon.example/users/holden/statuses/1"
	f.graph.nodes[701], f.graph.nodes[remoteNoteID] = holden, post

	elsewhere := &fakeElsewhere{}
	f.h.Reports.Elsewhere = elsewhere
	f.h.Reports.Config.ActivityPubHost = "activitypub-service"
	return f, elsewhere
}

func (f *fixture) reportOn(target int64, reason, details string) map[string]string {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"target_id": target, "reason_key": reason, "details": details, "forward": true})
	rec := f.call(http.MethodPost, "/abuse-reports", string(body), member(graceID), nil, f.h.Reports.Add)
	wantStatus(f.t, rec, http.StatusCreated)
	answer := map[string]string{}
	_ = json.Unmarshal(rec.Body.Bytes(), &answer)
	return answer
}

// Sent on, it goes to activitypub-service with the reason in English and
// the words, never who reported it, and the report says where it went.
func TestAReportSentOnGoesToTheServerOfThePost(t *testing.T) {
	f, elsewhere := forwardFixture(t)

	answer := f.reportOn(remoteNoteID, "spam", "Three times today.")

	if answer["forwarded_to"] != "mastodon.example" {
		t.Fatalf("answer %v", answer)
	}
	if elsewhere.host != "activitypub-service" || len(elsewhere.sent) != 1 {
		t.Fatalf("asked %q %+v", elsewhere.host, elsewhere.sent)
	}
	if got := elsewhere.sent[0]; got.TargetID != remoteNoteID || got.Content != "Spam. Three times today." || got.ReporterID != 0 {
		t.Errorf("sent %+v", got)
	}
	if got := f.cases.reports[1][0].ForwardedTo; got != "mastodon.example" {
		t.Errorf("the report says it went to %q", got)
	}
}

// Something from this server cannot be sent on, and nothing is kept.
func TestOnlyWhatIsFromAnotherServerCanBeSentOn(t *testing.T) {
	f, elsewhere := forwardFixture(t)

	body, _ := json.Marshal(map[string]any{"target_id": noteID, "reason_key": "spam", "forward": true})
	rec := f.call(http.MethodPost, "/abuse-reports", string(body), member(graceID), nil, f.h.Reports.Add)

	wantStatus(t, rec, http.StatusBadRequest)
	if len(elsewhere.sent) != 0 || len(f.cases.cases) != 0 {
		t.Error("something was sent or kept")
	}
}

// When it cannot be sent, it is kept here all the same, and says so.
func TestAReportThatCannotBeSentOnIsKept(t *testing.T) {
	f, elsewhere := forwardFixture(t)
	elsewhere.fail = true

	answer := f.reportOn(remoteNoteID, "spam", "")

	if answer["forwarded_to"] != "" || len(f.cases.cases) != 1 {
		t.Errorf("answer %v, %d cases", answer, len(f.cases.cases))
	}
	if f.cases.reports[1][0].ForwardedTo != "" {
		t.Error("recorded as sent")
	}
}

// A post from Bluesky is sent on through atproto-service, as the reporter,
// with Bluesky's name for the reason.
func TestAReportOfABlueskyPostIsSentAsTheReporter(t *testing.T) {
	f, elsewhere := forwardFixture(t)
	f.h.Reports.Config.ATProtoHost = "atproto-service"
	naomi := node(711, "node.actor.person-service.person.v1", "Naomi", 0)
	naomi.URI = "at://did:plc:naomi"
	post := node(712, "node.medium.text-service.note.v1", "Beltalowda", 711)
	post.URI = "at://did:plc:naomi/app.bsky.feed.post/3l3post"
	f.graph.nodes[711], f.graph.nodes[712] = naomi, post

	f.reportOn(712, "spam", "Three times today.")

	if elsewhere.host != "atproto-service" || len(elsewhere.sent) != 1 {
		t.Fatalf("asked %q %+v", elsewhere.host, elsewhere.sent)
	}
	if got := elsewhere.sent[0]; got.ReporterID != graceID || got.AtprotoReason != "com.atproto.moderation.defs#reasonSpam" {
		t.Errorf("sent %+v", got)
	}
}
