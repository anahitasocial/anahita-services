package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"anahita-libs/crypt"
	"anahita-libs/servicecalls"
)

// fakeMessages is message-service: Ada's messages to Grace, in
// conversation 5, and nothing else.
type fakeMessages struct {
	asked []servicecalls.MessagesAsked
}

func (f *fakeMessages) Messages(_ context.Context, _ string, asked servicecalls.MessagesAsked) (servicecalls.Excerpt, error) {
	f.asked = append(f.asked, asked)
	if asked.ConversationID != 5 || asked.ReporterID != graceID {
		return servicecalls.Excerpt{}, servicecalls.ErrNotFound
	}
	return servicecalls.Excerpt{AuthorID: adaID, Messages: []servicecalls.ExcerptMessage{
		{ID: 1, AuthorID: graceID, Text: "Who is this?", CreatedAt: time.Now()},
		{ID: 2, AuthorID: adaID, Text: "Make it so, or else.", Picked: true, CreatedAt: time.Now()},
	}}, nil
}

func messagesFixture(t *testing.T) (*fixture, *fakeMessages) {
	f := newFixture(t)
	seal, err := crypt.NewLocalCrypt("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	messages := &fakeMessages{}
	f.h.Reports.Messages, f.h.Reports.Seal = messages, seal
	return f, messages
}

func (f *fixture) reportMessages(target, conversation int64, ids ...int64) int {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{
		"target_id": target, "reason_key": "harassment",
		"messages": map[string]any{"conversation_id": conversation, "ids": ids},
	})
	return f.call(http.MethodPost, "/abuse-reports", string(body), member(graceID), nil, f.h.Reports.Add).Code
}

// THE RULE THIS GUARDS: the messages reported are kept in the report,
// sealed, and an administrator reads them in the case, who wrote each and
// which were picked.
func TestReportedMessagesAreKeptSealedAndReadByAdministrators(t *testing.T) {
	f, messages := messagesFixture(t)

	if status := f.reportMessages(adaID, 5, 2); status != http.StatusCreated {
		t.Fatalf("status %d", status)
	}
	if len(messages.asked) != 1 || messages.asked[0].MessageIDs[0] != 2 {
		t.Fatalf("asked %+v", messages.asked)
	}
	stored := f.cases.reports[1][0].Messages
	if stored == "" || strings.Contains(stored, "Make it so") {
		t.Fatalf("stored %q", stored)
	}

	rec := f.call(http.MethodGet, "/abuse-reports/cases/1", "", admin(), map[string]string{"id": "1"}, f.h.Cases.Read)
	wantStatus(t, rec, http.StatusOK)
	var detail struct {
		Reports []struct {
			Messages []struct {
				AuthorID int64  `json:"author_id"`
				Text     string `json:"text"`
				Picked   bool   `json:"picked"`
				Author   *struct {
					Name string `json:"name"`
				} `json:"author"`
			} `json:"messages"`
		} `json:"reports"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	got := detail.Reports[0].Messages
	if len(got) != 2 || got[1].Text != "Make it so, or else." || !got[1].Picked || got[0].Picked ||
		got[1].Author == nil || got[1].Author.Name != "Ada" {
		t.Errorf("read %s", rec.Body.String())
	}
}

// Messages go only with a person here as the target, and only theirs.
func TestReportedMessagesMustBeTheTargets(t *testing.T) {
	f, _ := messagesFixture(t)

	for name, c := range map[string]struct {
		target, conversation int64
		want                 int
	}{
		"a post":                 {noteID, 5, http.StatusBadRequest},
		"somebody else":          {moderatorID, 5, http.StatusBadRequest},
		"not the reporter's own": {adaID, 6, http.StatusNotFound},
	} {
		if status := f.reportMessages(c.target, c.conversation, 2); status != c.want {
			t.Errorf("%s: %d, want %d", name, status, c.want)
		}
	}
	if len(f.cases.cases) != 0 {
		t.Error("a case was opened")
	}
}

// Without the server's key nothing of a conversation can be kept.
func TestWithoutTheKeyMessagesCannotBeReported(t *testing.T) {
	f, _ := messagesFixture(t)
	f.h.Reports.Seal = nil

	if status := f.reportMessages(adaID, 5, 2); status != http.StatusServiceUnavailable {
		t.Errorf("status %d", status)
	}
}
