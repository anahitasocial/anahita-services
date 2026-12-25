package servicecalls

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// THE RULE THIS GUARDS: what a service answers comes back to the caller as
// an id or as the reason there is none, whatever the reason is.
func TestTheAnswersComeBack(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+PeoplePath, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("address") {
		case "naomi@rocinante.example":
			Answer(w, http.StatusOK, 42, "")
		case "refused@spam.example":
			Answer(w, http.StatusForbidden, 0, "lookup_refused")
		case "away@quiet.example":
			Answer(w, http.StatusConflict, 0, "site_private")
		case "broken@down.example":
			Answer(w, http.StatusBadGateway, 0, "lookup_failed")
		default:
			Answer(w, http.StatusNotFound, 0, "lookup_not_found")
		}
	})
	mux.HandleFunc("GET "+PostsPath, func(w http.ResponseWriter, r *http.Request) {
		Answer(w, http.StatusOK, 7, "")
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	host, port, _ := net.SplitHostPort(server.Listener.Addr().String())

	client := &Client{http: &http.Client{Timeout: time.Second}, scheme: "http", port: port}
	ctx := context.Background()

	if id, err := client.Person(ctx, host, "naomi@rocinante.example"); err != nil || id != 42 {
		t.Errorf("found: %d %v", id, err)
	}
	for address, want := range map[string]error{
		"nobody@rocinante.example": ErrNotFound,
		"refused@spam.example":     ErrRefused,
		"away@quiet.example":       ErrNotFederating,
		"broken@down.example":      ErrFailed,
	} {
		if _, err := client.Person(ctx, host, address); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", address, err, want)
		}
	}
	if id, err := client.Post(ctx, host, "https://rocinante.example/notes/1"); err != nil || id != 7 {
		t.Errorf("post: %d %v", id, err)
	}
}

// A report from another server comes back as the case it joined, or as why
// it was not added: nothing here by that id, or that server too often.
func TestAServerReportComesBack(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+AbuseReportsPath, func(w http.ResponseWriter, r *http.Request) {
		var report ServerReport
		_ = json.NewDecoder(r.Body).Decode(&report)
		switch {
		case report.Server == "busy.example":
			Answer(w, http.StatusTooManyRequests, 0, "too_many")
		case report.TargetID == 9:
			Answer(w, http.StatusOK, 3, "")
		default:
			Answer(w, http.StatusNotFound, 0, "not_found")
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	host, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	client := &Client{http: &http.Client{Timeout: time.Second}, scheme: "http", port: port}
	ctx := context.Background()

	if id, err := client.AddServerReport(ctx, host, ServerReport{TargetID: 9, Server: "tycho.example"}); err != nil || id != 3 {
		t.Errorf("added: %d %v", id, err)
	}
	if _, err := client.AddServerReport(ctx, host, ServerReport{TargetID: 8, Server: "tycho.example"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("nothing there: %v", err)
	}
	if _, err := client.AddServerReport(ctx, host, ServerReport{TargetID: 9, Server: "busy.example"}); !errors.Is(err, ErrTooMany) {
		t.Errorf("too many: %v", err)
	}
}

// An appeal made at sign-in comes back as its id, or as why it was not
// filed: not the person's, appealed already, or too late.
func TestAnAppealComesBack(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+AppealsPath, func(w http.ResponseWriter, r *http.Request) {
		var appeal Appeal
		_ = json.NewDecoder(r.Body).Decode(&appeal)
		switch appeal.LogID {
		case 1:
			Answer(w, http.StatusOK, 4, "")
		case 2:
			Answer(w, http.StatusConflict, 0, "appealed_already")
		case 3:
			Answer(w, http.StatusGone, 0, "appeal_closed")
		default:
			Answer(w, http.StatusNotFound, 0, "not_found")
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	host, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	client := &Client{http: &http.Client{Timeout: time.Second}, scheme: "http", port: port}
	ctx := context.Background()

	if id, err := client.AddAppeal(ctx, host, Appeal{LogID: 1, PersonID: 5, Text: "It was a quote."}); err != nil || id != 4 {
		t.Errorf("filed: %d %v", id, err)
	}
	for logID, want := range map[int64]error{2: ErrAppealed, 3: ErrClosed, 9: ErrNotFound} {
		if _, err := client.AddAppeal(ctx, host, Appeal{LogID: logID, PersonID: 5, Text: "Again."}); !errors.Is(err, want) {
			t.Errorf("log %d: %v, want %v", logID, err, want)
		}
	}
}

// How long a profile's posts may be comes back as the service said, and a
// service that cannot say is an error, never a limit.
func TestAPostLimitComesBack(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+PostLimitsPath, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("profile_id") {
		case "7":
			AnswerPostLimit(w, PostLimit{MaxLength: 300, CaptionMaxBytes: 20000})
		case "9":
			http.Error(w, "", http.StatusInternalServerError)
		default:
			AnswerPostLimit(w, PostLimit{})
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	host, port, _ := net.SplitHostPort(server.Listener.Addr().String())

	client := &Client{http: &http.Client{Timeout: time.Second}, scheme: "http", port: port}
	ctx := context.Background()

	if limit, err := client.PostLimit(ctx, host, 7); err != nil || limit.MaxLength != 300 || limit.CaptionMaxBytes != 20000 {
		t.Errorf("connected: %d %v, want 300", limit, err)
	}
	if limit, err := client.PostLimit(ctx, host, 8); err != nil || limit != (PostLimit{}) {
		t.Errorf("not connected: %d %v, want 0", limit, err)
	}
	if _, err := client.PostLimit(ctx, host, 9); !errors.Is(err, ErrFailed) {
		t.Errorf("a service that cannot say: %v, want ErrFailed", err)
	}
}

// The messages somebody reports come back opened, or as why they cannot.
func TestReportedMessagesComeBack(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+MessagesPath, func(w http.ResponseWriter, r *http.Request) {
		var asked MessagesAsked
		_ = json.NewDecoder(r.Body).Decode(&asked)
		switch asked.ConversationID {
		case 1:
			AnswerExcerpt(w, Excerpt{AuthorID: 9, Messages: []ExcerptMessage{
				{ID: 3, AuthorID: 9, Text: "Engage.", Picked: true},
			}})
		case 2:
			Answer(w, http.StatusBadRequest, 0, "mixed")
		default:
			Answer(w, http.StatusNotFound, 0, "not_found")
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	host, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	client := &Client{http: &http.Client{Timeout: time.Second}, scheme: "http", port: port}
	ctx := context.Background()

	excerpt, err := client.Messages(ctx, host, MessagesAsked{ReporterID: 5, ConversationID: 1, MessageIDs: []int64{3}})
	if err != nil || excerpt.AuthorID != 9 || len(excerpt.Messages) != 1 || !excerpt.Messages[0].Picked {
		t.Errorf("found: %+v %v", excerpt, err)
	}
	if _, err := client.Messages(ctx, host, MessagesAsked{ConversationID: 2}); !errors.Is(err, ErrMixed) {
		t.Errorf("mixed: %v", err)
	}
	if _, err := client.Messages(ctx, host, MessagesAsked{ConversationID: 3}); !errors.Is(err, ErrNotFound) {
		t.Errorf("not found: %v", err)
	}
}

// A person's conversations, and a page of messages, come back as asked.
func TestConversationsComeBack(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+ConversationsPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("person_id") != "5" || r.URL.Query().Get("offset") != "100" {
			Answer(w, http.StatusNotFound, 0, "not_found")
			return
		}
		AnswerJSON(w, []Conversation{{ID: 1, Network: "activitypub", People: []int64{9}}})
	})
	mux.HandleFunc("GET "+ConversationMessagesPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("after") != "3" {
			Answer(w, http.StatusBadGateway, 0, "failed")
			return
		}
		AnswerJSON(w, []ExcerptMessage{{ID: 4, AuthorID: 9, Withheld: true}})
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	host, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	client := &Client{http: &http.Client{Timeout: time.Second}, scheme: "http", port: port}
	ctx := context.Background()

	list, err := client.Conversations(ctx, host, 5, 100, 100)
	if err != nil || len(list) != 1 || list[0].People[0] != 9 {
		t.Errorf("conversations: %+v %v", list, err)
	}
	if _, err := client.Conversations(ctx, host, 6, 0, 100); !errors.Is(err, ErrNotFound) {
		t.Errorf("nobody: %v", err)
	}
	messages, err := client.ConversationMessages(ctx, host, 5, 1, 3, 100)
	if err != nil || len(messages) != 1 || !messages[0].Withheld {
		t.Errorf("messages: %+v %v", messages, err)
	}
	if _, err := client.ConversationMessages(ctx, host, 5, 1, 0, 100); !errors.Is(err, ErrFailed) {
		t.Errorf("failed: %v", err)
	}
}
