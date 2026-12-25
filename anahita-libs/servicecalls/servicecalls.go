// Package servicecalls is the installation's services calling each other
// over HTTP, where there is no gRPC: import-export-worker asking
// activitypub-service and atproto-service to find a person or a post on
// another server and keep it (roadmap row 124), abuse-report-service
// asking them to send a report on to that server (row 177), and
// activitypub-service telling abuse-report-service of a report another
// server sent here (row 177), the services that take posts asking
// atproto-service how long a profile's posts may be (anahita-web row 224),
// auth-service handing abuse-report-service an appeal made at sign-in
// to an account that cannot be used (anahita-web row 158), and
// abuse-report-service asking message-service for the messages somebody
// reports (anahita-web row 123), and import-export-worker asking it for a
// person's conversations, for their download.
//
// On a port of its own, Port, which the gateway never routes, so nothing
// from outside reaches it; and with TLS on, as everywhere but development,
// only a caller holding a certificate from the installation's authority is
// answered (anahita-libs/grpctls). Nobody signed in is involved: whoever
// calls has decided already that the person may.
package servicecalls

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"anahita-libs/grpctls"
)

// Port is where the calls are answered.
const Port = "8443"

// The two calls.
const (
	// PeoplePath finds a person by address: alice@mastodon.social, or a
	// Bluesky handle.
	PeoplePath = "/internal/people"
	// PostsPath finds a post by its ActivityPub id or its at:// address.
	PostsPath = "/internal/posts"
	// ReportsPath sends a report on, to the server of the reported post or
	// profile (roadmap row 177): activitypub-service sends a Flag in the
	// installation's name, atproto-service a report from the reporter's
	// Bluesky account.
	ReportsPath = "/internal/reports"
	// AbuseReportsPath is abuse-report-service's: a report from another
	// server, about something here, added as anybody's is (row 177).
	AbuseReportsPath = "/internal/abuse-reports"
	// AppealsPath is abuse-report-service's too: an appeal of a decision
	// about a person who cannot sign in, disabled or deleted by an
	// administrator, made on the sign-in page (anahita-web row 158).
	AppealsPath = "/internal/appeals"
	// PostLimitsPath is how long a profile's posts may be, and how large
	// their videos' caption files, where a network it posts to takes less
	// than the installation does: atproto-service says 300 letters and
	// 20,000 bytes for a profile with a Bluesky account connected
	// (anahita-web rows 224 and 231).
	PostLimitsPath = "/internal/post-limits"
	// MessagesPath is message-service's: the messages a person reports, and
	// the few before them, opened, as that person reads them (anahita-web
	// row 123).
	MessagesPath = "/internal/messages"
	// ConversationsPath is message-service's too: a page of the
	// conversations a person is in, for their download.
	ConversationsPath = "/internal/conversations"
	// ConversationMessagesPath is a page of one of them's messages, oldest
	// first, opened, with those of anybody who keeps theirs out of other
	// people's downloads withheld.
	ConversationMessagesPath = "/internal/conversation-messages"
)

// Conversation is one conversation a person is in: its network, the
// others in it, and when it began.
type Conversation struct {
	ID        int64     `json:"id"`
	Network   string    `json:"network"`
	People    []int64   `json:"people"`
	CreatedAt time.Time `json:"created_at"`
}

// MessagesAsked is what is asked for: who reports, in which conversation,
// and the messages they picked.
type MessagesAsked struct {
	ReporterID     int64   `json:"reporter_id"`
	ConversationID int64   `json:"conversation_id"`
	MessageIDs     []int64 `json:"message_ids"`
}

// Excerpt is the answer: whose messages were picked, and those messages
// with the few before them, oldest first.
type Excerpt struct {
	AuthorID int64            `json:"author_id"`
	Messages []ExcerptMessage `json:"messages"`
}

// ExcerptMessage is one message, as another service is given it: its
// words and the post it shared; in a report, whether the reporter picked
// it; in a download, whether its author kept it out (Withheld, with no
// words and no post).
type ExcerptMessage struct {
	ID        int64     `json:"id"`
	AuthorID  int64     `json:"author_id"`
	Text      string    `json:"text,omitempty"`
	PostID    int64     `json:"post_id,omitempty"`
	Picked    bool      `json:"picked,omitempty"`
	Withheld  bool      `json:"withheld,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// PostLimit is the answer: the most characters a profile's post may have,
// and the most bytes a caption file of its videos may, each 0 where
// nothing here limits it beyond the installation's own.
type PostLimit struct {
	MaxLength       int   `json:"max_length"`
	CaptionMaxBytes int64 `json:"caption_max_bytes,omitempty"`
}

// ServerReport is a report another server sent: what it is about here, the
// server, and its words.
type ServerReport struct {
	TargetID int64  `json:"target_id"`
	Server   string `json:"server"`
	Content  string `json:"content"`
}

// Appeal is an appeal made at sign-in: the decision, by its id in the
// moderation log, the person appealing, whose password or code was just
// checked, and their words.
type Appeal struct {
	LogID    int64  `json:"log_id"`
	PersonID int64  `json:"person_id"`
	Text     string `json:"text"`
}

// Report is what is sent on: the post or profile reported, the words, and
// for Bluesky, who reported it and Bluesky's name for the reason.
type Report struct {
	TargetID int64  `json:"target_id"`
	Content  string `json:"content"`
	// Bluesky's alone: a report there is the reporter's own.
	ReporterID    int64  `json:"reporter_id,omitempty"`
	AtprotoReason string `json:"atproto_reason,omitempty"`
}

// Sent is the answer to a report sent on: where it went, a server's name,
// or bsky.app.
type Sent struct {
	To string `json:"to"`
}

// Found is the answer: what was found, as kept here.
type Found struct {
	ID int64 `json:"id"`
}

// Refusal is the answer when nothing was found, with why.
type Refusal struct {
	Error string `json:"error"`
}

// What a call can come to, besides an id.
var (
	// ErrNotFound: nobody, or nothing that can be kept, at that address.
	ErrNotFound = errors.New("not found")
	// ErrRefused: on a server, or an account, the installation refuses.
	ErrRefused = errors.New("refused")
	// ErrNotFederating: the installation does not take part in that network.
	ErrNotFederating = errors.New("not federating")
	// ErrFailed: the other server could not be reached or understood.
	ErrFailed = errors.New("failed")
	// ErrTooMany: the caller, or whoever it speaks for, asked too often.
	ErrTooMany = errors.New("too many")
	// ErrAppealed: the decision has been appealed already, once being all.
	ErrAppealed = errors.New("appealed already")
	// ErrClosed: the time to appeal the decision is over.
	ErrClosed = errors.New("appeal closed")
	// ErrMixed: the messages picked are not all one other person's.
	ErrMixed = errors.New("not one author")
)

// Serve answers handler on Port, and returns only if it cannot.
func Serve(handler http.Handler) error {
	config, err := grpctls.InternalServerConfig()
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              ":" + Port,
		Handler:           handler,
		TLSConfig:         config,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("servicecalls: answering on :%s, TLS %v", Port, config != nil)
	if config != nil {
		return server.ListenAndServeTLS("", "")
	}
	return server.ListenAndServe()
}

// Answer writes a call's answer: the id, or the refusal with its status.
func Answer(w http.ResponseWriter, status int, id int64, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status == http.StatusOK {
		_ = json.NewEncoder(w).Encode(Found{ID: id})
		return
	}
	_ = json.NewEncoder(w).Encode(Refusal{Error: reason})
}

// Client calls the services.
type Client struct {
	http   *http.Client
	scheme string
	// Port, but in this package's tests.
	port string
}

// NewClient is a client presenting this service's certificate, or plain
// HTTP in development.
func NewClient(timeout time.Duration) (*Client, error) {
	config, err := grpctls.InternalClientConfig()
	if err != nil {
		return nil, err
	}
	client := &Client{http: &http.Client{Timeout: timeout}, scheme: "http", port: Port}
	if config != nil {
		client.scheme = "https"
		client.http.Transport = &http.Transport{TLSClientConfig: config.Clone()}
	}
	return client, nil
}

// Person asks the service at host (activitypub-service, atproto-service) to
// find somebody by address and keep them; their node's id here.
func (c *Client) Person(ctx context.Context, host, address string) (int64, error) {
	return c.call(ctx, host, PeoplePath, url.Values{"address": {address}})
}

// Post asks it to find a post by its address and keep it.
func (c *Client) Post(ctx context.Context, host, uri string) (int64, error) {
	return c.call(ctx, host, PostsPath, url.Values{"uri": {uri}})
}

func (c *Client) call(ctx context.Context, host, path string, query url.Values) (int64, error) {
	address := fmt.Sprintf("%s://%s:%s%s?%s", c.scheme, host, c.port, path, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var found Found
		if err := json.NewDecoder(res.Body).Decode(&found); err != nil || found.ID == 0 {
			return 0, fmt.Errorf("%w: an answer with no id", ErrFailed)
		}
		return found.ID, nil
	case http.StatusNotFound:
		return 0, ErrNotFound
	case http.StatusForbidden:
		return 0, ErrRefused
	case http.StatusConflict:
		return 0, ErrNotFederating
	default:
		return 0, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// SendReport asks the service at host to send a report on, and answers
// where it went.
func (c *Client) SendReport(ctx context.Context, host string, report Report) (string, error) {
	body, err := json.Marshal(report)
	if err != nil {
		return "", err
	}
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, ReportsPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var sent Sent
		if err := json.NewDecoder(res.Body).Decode(&sent); err != nil || sent.To == "" {
			return "", fmt.Errorf("%w: an answer with no destination", ErrFailed)
		}
		return sent.To, nil
	case http.StatusNotFound:
		return "", ErrNotFound
	case http.StatusForbidden:
		return "", ErrRefused
	case http.StatusConflict:
		return "", ErrNotFederating
	default:
		return "", fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// PostLimit asks the service at host how long a profile's posts may be,
// and how large their caption files: 0 where it does not limit them.
func (c *Client) PostLimit(ctx context.Context, host string, profileID int64) (PostLimit, error) {
	query := url.Values{"profile_id": {fmt.Sprint(profileID)}}
	address := fmt.Sprintf("%s://%s:%s%s?%s", c.scheme, host, c.port, PostLimitsPath, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return PostLimit{}, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return PostLimit{}, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return PostLimit{}, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
	var limit PostLimit
	if err := json.NewDecoder(res.Body).Decode(&limit); err != nil || limit.MaxLength < 0 || limit.CaptionMaxBytes < 0 {
		return PostLimit{}, fmt.Errorf("%w: an answer with no limit", ErrFailed)
	}
	return limit, nil
}

// AnswerPostLimit writes how long a profile's posts may be, and how large
// their caption files: 0 for no limit of the service's own.
func AnswerPostLimit(w http.ResponseWriter, limit PostLimit) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(limit)
}

// AnswerSent writes where a report went.
func AnswerSent(w http.ResponseWriter, to string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(Sent{To: to})
}

// AddServerReport asks abuse-report-service, at host, to add a report from
// another server; the case it joined.
func (c *Client) AddServerReport(ctx context.Context, host string, report ServerReport) (int64, error) {
	body, err := json.Marshal(report)
	if err != nil {
		return 0, err
	}
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, AbuseReportsPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var found Found
		if err := json.NewDecoder(res.Body).Decode(&found); err != nil || found.ID == 0 {
			return 0, fmt.Errorf("%w: an answer with no id", ErrFailed)
		}
		return found.ID, nil
	case http.StatusNotFound:
		return 0, ErrNotFound
	case http.StatusTooManyRequests:
		return 0, ErrTooMany
	default:
		return 0, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// AddAppeal asks abuse-report-service, at host, to file an appeal made at
// sign-in; the appeal's id.
func (c *Client) AddAppeal(ctx context.Context, host string, appeal Appeal) (int64, error) {
	body, err := json.Marshal(appeal)
	if err != nil {
		return 0, err
	}
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, AppealsPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var found Found
		if err := json.NewDecoder(res.Body).Decode(&found); err != nil || found.ID == 0 {
			return 0, fmt.Errorf("%w: an answer with no id", ErrFailed)
		}
		return found.ID, nil
	case http.StatusNotFound:
		return 0, ErrNotFound
	case http.StatusConflict:
		return 0, ErrAppealed
	case http.StatusGone:
		return 0, ErrClosed
	default:
		return 0, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// AnswerExcerpt writes the messages asked for.
func AnswerExcerpt(w http.ResponseWriter, excerpt Excerpt) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(excerpt)
}

// Messages asks message-service, at host, for the messages a person
// reports: ErrNotFound when they are not that person's to report, in a
// conversation they are in, and ErrMixed when they are not all one other
// person's.
func (c *Client) Messages(ctx context.Context, host string, asked MessagesAsked) (Excerpt, error) {
	body, err := json.Marshal(asked)
	if err != nil {
		return Excerpt{}, err
	}
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, MessagesPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return Excerpt{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return Excerpt{}, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var excerpt Excerpt
		if err := json.NewDecoder(res.Body).Decode(&excerpt); err != nil || excerpt.AuthorID == 0 {
			return Excerpt{}, fmt.Errorf("%w: an answer with no author", ErrFailed)
		}
		return excerpt, nil
	case http.StatusNotFound:
		return Excerpt{}, ErrNotFound
	case http.StatusBadRequest:
		return Excerpt{}, ErrMixed
	default:
		return Excerpt{}, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// AnswerJSON writes what was asked for.
func AnswerJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(value)
}

// Conversations asks message-service, at host, for a page of the
// conversations a person is in.
func (c *Client) Conversations(ctx context.Context, host string, personID int64, offset, limit uint64) ([]Conversation, error) {
	query := url.Values{
		"person_id": {fmt.Sprint(personID)},
		"offset":    {fmt.Sprint(offset)},
		"limit":     {fmt.Sprint(limit)},
	}
	list := []Conversation{}
	return list, c.get(ctx, host, ConversationsPath, query, &list)
}

// ConversationMessages asks message-service, at host, for a page of a
// conversation's messages, oldest first, after afterID, as the person may
// have them in their download.
func (c *Client) ConversationMessages(ctx context.Context, host string, personID, conversationID, afterID int64, limit uint64) ([]ExcerptMessage, error) {
	query := url.Values{
		"person_id":       {fmt.Sprint(personID)},
		"conversation_id": {fmt.Sprint(conversationID)},
		"after":           {fmt.Sprint(afterID)},
		"limit":           {fmt.Sprint(limit)},
	}
	list := []ExcerptMessage{}
	return list, c.get(ctx, host, ConversationMessagesPath, query, &list)
}

// get asks for something and reads the answer into into.
func (c *Client) get(ctx context.Context, host, path string, query url.Values, into any) error {
	address := fmt.Sprintf("%s://%s:%s%s?%s", c.scheme, host, c.port, path, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		if err := json.NewDecoder(res.Body).Decode(into); err != nil {
			return fmt.Errorf("%w: %v", ErrFailed, err)
		}
		return nil
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}
