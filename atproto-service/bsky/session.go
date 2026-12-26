package bsky

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Writing to Bluesky, as an account somebody here connected.
//
// An account is written to at the server that holds it, which is found
// from the account's lasting name. Whoever connects one gives a password
// made for an app, once; it is exchanged there for two tokens, one that
// lasts a couple of hours and is used for each thing written, and one
// that lasts longer and gets the next of the first. The password itself
// is not kept.

var (
	// ErrDenied is the account's server refusing who is asking: a wrong
	// password, or a token it no longer takes.
	ErrDenied = errors.New("the account's server refused")
	// ErrExpired is the short token having run out: the long one gets
	// another.
	ErrExpired = errors.New("the token has expired")
)

// Session is what an account's server gives for a password, or for the
// long token.
type Session struct {
	DID        string `json:"did"`
	Handle     string `json:"handle"`
	AccessJWT  string `json:"accessJwt"`
	RefreshJWT string `json:"refreshJwt"`
}

// The scopes of a short token that may reach direct messages: given for
// the account's own password, and for an app password made to allow them.
// An ordinary app password's is "com.atproto.appPass".
const (
	scopeAccess     = "com.atproto.access"
	scopePrivileged = "com.atproto.appPassPrivileged"
)

// AllowsMessages says whether a short token may reach the account's
// direct messages: Bluesky's server passes chat on only for its own
// password or an app password made with "Allow access to your direct
// messages", and answers any other "Bad token method". The token's scope
// says which, so nothing need be asked; it is read, not checked, for the
// server checks it when it is used.
func AllowsMessages(accessJWT string) bool {
	parts := strings.Split(accessJWT, ".")
	if len(parts) != 3 {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return false
	}
	var claims struct {
		Scope string `json:"scope"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return false
	}
	return claims.Scope == scopeAccess || claims.Scope == scopePrivileged
}

// Ref names one record and exactly what it said when it was named.
type Ref struct {
	URI string `json:"uri"`
	CID string `json:"cid"`
}

// PDSOf finds the server that holds an account, from the account's
// lasting name. `directory` is where did:plc names are looked up
// ("https://plc.directory").
func (c *Client) PDSOf(ctx context.Context, directory, did string) (string, error) {
	var address string
	switch {
	case strings.HasPrefix(did, "did:plc:") && ValidDID(did):
		address = directory + "/" + did
	case strings.HasPrefix(did, "did:web:") && ValidDID(did):
		host, err := url.PathUnescape(strings.TrimPrefix(did, "did:web:"))
		if err != nil || strings.ContainsAny(host, "/?#@") {
			return "", fmt.Errorf("%w: %s", ErrUnreadable, did)
		}
		address = "https://" + host + "/.well-known/did.json"
	default:
		return "", fmt.Errorf("%w: %s", ErrUnreadable, did)
	}

	var document struct {
		Service []struct {
			ID       string `json:"id"`
			Type     string `json:"type"`
			Endpoint string `json:"serviceEndpoint"`
		} `json:"service"`
	}
	if err := c.call(ctx, http.MethodGet, address, "", nil, &document); err != nil {
		return "", err
	}
	for _, service := range document.Service {
		if service.Type != "AtprotoPersonalDataServer" || !strings.HasSuffix(service.ID, "#atproto_pds") {
			continue
		}
		parsed, err := url.Parse(service.Endpoint)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			break
		}
		return "https://" + parsed.Host, nil
	}
	return "", fmt.Errorf("%w: %s names no server", ErrUnreadable, did)
}

// CreateSession exchanges a password for the two tokens.
func (c *Client) CreateSession(ctx context.Context, pds, identifier, password string) (*Session, error) {
	session := &Session{}
	err := c.call(ctx, http.MethodPost, pds+"/xrpc/com.atproto.server.createSession", "",
		map[string]string{"identifier": identifier, "password": password}, session)
	if err != nil {
		return nil, err
	}
	return session, nil
}

// RefreshSession exchanges the long token for a new pair. The one given
// is spent.
func (c *Client) RefreshSession(ctx context.Context, pds, refreshJWT string) (*Session, error) {
	session := &Session{}
	if err := c.call(ctx, http.MethodPost, pds+"/xrpc/com.atproto.server.refreshSession", refreshJWT, nil, session); err != nil {
		return nil, err
	}
	return session, nil
}

// CreateRecord writes one record among an account's own, by the name
// given. Written twice by one name, it is written once.
func (c *Client) CreateRecord(ctx context.Context, pds, accessJWT, did, collection, rkey string, record any) error {
	err := c.call(ctx, http.MethodPost, pds+"/xrpc/com.atproto.repo.putRecord", accessJWT, map[string]any{
		"repo": did, "collection": collection, "rkey": rkey, "record": record,
	}, nil)
	return err
}

// DeleteRecord removes one of an account's records. One that is not there
// is no error.
func (c *Client) DeleteRecord(ctx context.Context, pds, accessJWT, did, collection, rkey string) error {
	return c.call(ctx, http.MethodPost, pds+"/xrpc/com.atproto.repo.deleteRecord", accessJWT, map[string]any{
		"repo": did, "collection": collection, "rkey": rkey,
	}, nil)
}

// GetRecord reads one of an account's records as it is, every field of
// it, from the server that holds it. Nothing needs signing in for. ErrNobody
// when there is no such record.
func (c *Client) GetRecord(ctx context.Context, pds, did, collection, rkey string) (map[string]any, error) {
	query := url.Values{"repo": {did}, "collection": {collection}, "rkey": {rkey}}
	var answer struct {
		Value map[string]any `json:"value"`
	}
	if err := c.call(ctx, http.MethodGet, pds+"/xrpc/com.atproto.repo.getRecord?"+query.Encode(), "", nil, &answer); err != nil {
		return nil, err
	}
	if answer.Value == nil {
		return nil, fmt.Errorf("%w: a record with nothing in it", ErrUnreadable)
	}
	return answer.Value, nil
}

// ThreadgateCollection is the kind of record that says who may answer a
// post and which answers under it are hidden. It is named as the post is,
// in the same account's repository.
const ThreadgateCollection = "app.bsky.feed.threadgate"

// ThreadgateHiddenMax is the most replies a threadgate may hide.
const ThreadgateHiddenMax = 300

// FollowCollection is the kind of record a follow is.
const FollowCollection = "app.bsky.graph.follow"

// BlockCollection is the kind of record a block is: written to the
// account's own repository, it blocks the account named in it on
// Bluesky, as blocking in Bluesky's app does. Its record has the same
// shape as a follow's.
const BlockCollection = "app.bsky.graph.block"

// OutFollow is a follow as it is written: of which account.
type OutFollow struct {
	Type      string `json:"$type"`
	Subject   string `json:"subject"`
	CreatedAt string `json:"createdAt"`
}

// Follows says whether an account follows another already, asked as the
// account itself, of its own server.
func (c *Client) Follows(ctx context.Context, pds, accessJWT, did string) (bool, error) {
	var profile struct {
		Viewer struct {
			Following string `json:"following"`
		} `json:"viewer"`
	}
	address := pds + "/xrpc/app.bsky.actor.getProfile?" + url.Values{"actor": {did}}.Encode()
	if err := c.call(ctx, http.MethodGet, address, accessJWT, nil, &profile); err != nil {
		return false, err
	}
	return profile.Viewer.Following != "", nil
}

// Notification is one thing somebody did to an account or to what it
// posted, as the account is told of it.
type Notification struct {
	// The record of what they did: their like, their repost, their reply.
	URI    string `json:"uri"`
	Author struct {
		DID         string         `json:"did"`
		Handle      string         `json:"handle"`
		DisplayName string         `json:"displayName"`
		Description string         `json:"description"`
		Avatar      string         `json:"avatar"`
		Labels      []ProfileLabel `json:"labels"`
	} `json:"author"`
	// "like", "repost", "reply", "follow", and others that are left.
	Reason string `json:"reason"`
	// What it was done to, for a like or a repost.
	ReasonSubject string          `json:"reasonSubject"`
	Record        json.RawMessage `json:"record"`
	IndexedAt     string          `json:"indexedAt"`
}

// Notifications reads what an account was lately told of, newest first,
// asked as the account itself, of its own server.
func (c *Client) Notifications(ctx context.Context, pds, accessJWT string, limit int) ([]Notification, error) {
	var page struct {
		Notifications []Notification `json:"notifications"`
	}
	address := pds + "/xrpc/app.bsky.notification.listNotifications?" + url.Values{"limit": {fmt.Sprint(limit)}}.Encode()
	if err := c.call(ctx, http.MethodGet, address, accessJWT, nil, &page); err != nil {
		return nil, err
	}
	return page.Notifications, nil
}

// UploadBlob gives a file to an account's server, to be named in a record
// written afterwards: a picture of a post, or of a link's card.
func (c *Client) UploadBlob(ctx context.Context, pds, accessJWT string, content []byte, mimeType string) (*OutBlob, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, pds+"/xrpc/com.atproto.repo.uploadBlob", bytes.NewReader(content))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Authorization", "Bearer "+accessJWT)

	client := c.http
	if strings.HasPrefix(mimeType, "video/") && c.slow != nil {
		client = c.slow
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		var refused xrpcError
		_ = json.Unmarshal(raw, &refused)
		switch {
		case refused.Error == "ExpiredToken":
			return nil, ErrExpired
		case resp.StatusCode == http.StatusUnauthorized, refused.Error == "InvalidToken":
			return nil, fmt.Errorf("%w: %s", ErrDenied, refused.Error)
		}
		return nil, fmt.Errorf("%w: status %d %s: %s", ErrUnreadable, resp.StatusCode, refused.Error, refused.Message)
	}

	var answer struct {
		Blob *OutBlob `json:"blob"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil || answer.Blob == nil || answer.Blob.Ref.Link == "" {
		return nil, fmt.Errorf("%w: no file was named", ErrUnreadable)
	}
	return answer.Blob, nil
}

// RefOf reads what a post is named by now, and the post that began the
// thread it is in (itself, when it began one). ErrNobody when the post is
// not there.
func (c *Client) RefOf(ctx context.Context, uri string) (post, root *Ref, err error) {
	var page struct {
		Posts []struct {
			URI    string `json:"uri"`
			CID    string `json:"cid"`
			Record struct {
				Reply *struct {
					Root Ref `json:"root"`
				} `json:"reply"`
			} `json:"record"`
		} `json:"posts"`
	}
	if err := c.xrpc(ctx, "app.bsky.feed.getPosts", url.Values{"uris": {uri}}, &page); err != nil {
		return nil, nil, err
	}
	for _, each := range page.Posts {
		if each.URI != uri || each.CID == "" {
			continue
		}
		post = &Ref{URI: each.URI, CID: each.CID}
		root = post
		if each.Record.Reply != nil && each.Record.Reply.Root.URI != "" && each.Record.Reply.Root.CID != "" {
			root = &Ref{URI: each.Record.Reply.Root.URI, CID: each.Record.Reply.Root.CID}
		}
		return post, root, nil
	}
	return nil, nil, ErrNobody
}

// RecordRefOf reads what one of an account's own posts is named by, from
// the server that holds it, and the post that began its thread: as RefOf
// does, without waiting for the AppView to have seen it. So a thread
// written a moment ago can be answered at once (roadmap row 101).
// ErrNobody when the post is not there yet.
func (c *Client) RecordRefOf(ctx context.Context, pds, uri string) (post, root *Ref, err error) {
	did, rkey, ok := ParsePostURI(uri)
	if !ok {
		return nil, nil, ErrNobody
	}
	query := url.Values{"repo": {did}, "collection": {PostCollection}, "rkey": {rkey}}
	var answer struct {
		URI   string `json:"uri"`
		CID   string `json:"cid"`
		Value struct {
			Reply *struct {
				Root Ref `json:"root"`
			} `json:"reply"`
		} `json:"value"`
	}
	if err := c.call(ctx, http.MethodGet, pds+"/xrpc/com.atproto.repo.getRecord?"+query.Encode(), "", nil, &answer); err != nil {
		return nil, nil, err
	}
	if answer.CID == "" {
		return nil, nil, ErrNobody
	}
	post = &Ref{URI: uri, CID: answer.CID}
	root = post
	if answer.Value.Reply != nil && answer.Value.Reply.Root.URI != "" && answer.Value.Reply.Root.CID != "" {
		root = &Ref{URI: answer.Value.Reply.Root.URI, CID: answer.Value.Reply.Root.CID}
	}
	return post, root, nil
}

// ModerationService is Bluesky's own moderation service, which a report
// made on Bluesky goes to, unless the person chose another.
const ModerationService = "did:plc:ar7c4by46qjdydhdevvrndac"

// Report is a report made as an account: why, in Bluesky's words
// (com.atproto.moderation.defs), the reporter's own words, and of what.
type Report struct {
	ReasonType string `json:"reasonType"`
	Reason     string `json:"reason,omitempty"`
	Subject    any    `json:"subject"`
}

// RepoSubject is a report's subject when it is an account.
func RepoSubject(did string) any {
	return map[string]string{"$type": "com.atproto.admin.defs#repoRef", "did": did}
}

// PostSubject is a report's subject when it is a post, named by its
// address and the hash of the version reported.
func PostSubject(post *Ref) any {
	return map[string]string{"$type": "com.atproto.repo.strongRef", "uri": post.URI, "cid": post.CID}
}

// CreateReport reports something as the account, through its own server,
// to the moderation service named (com.atproto.moderation.createReport):
// the account's server passes it on, as Bluesky's own app has it do.
func (c *Client) CreateReport(ctx context.Context, pds, accessJWT, service string, report Report) error {
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return c.sendWith(ctx, c.http, http.MethodPost, pds+"/xrpc/com.atproto.moderation.createReport", accessJWT,
		"application/json", raw, nil, map[string]string{"atproto-proxy": service + "#atproto_labeler"})
}

// call asks a server something as JSON and reads its answer as JSON.
func (c *Client) call(ctx context.Context, method, address, token string, body, into any) error {
	var sent []byte
	contentType := ""
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent, contentType = raw, "application/json"
	}
	return c.send(ctx, c.http, method, address, token, contentType, sent, into)
}

// send asks with `client`, sending `body` as `contentType` when there is
// one, and reads the answer into `into`.
func (c *Client) send(ctx context.Context, client *http.Client, method, address, token, contentType string, body []byte, into any) error {
	return c.sendWith(ctx, client, method, address, token, contentType, body, into, nil)
}

// sendWith is send, with headers of the caller's own besides.
func (c *Client) sendWith(ctx context.Context, client *http.Client, method, address, token, contentType string, body []byte, into any, headers map[string]string) error {
	var sent io.Reader
	if body != nil {
		sent = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, sent)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return err
	}

	if resp.StatusCode != http.StatusOK {
		var refused xrpcError
		_ = json.Unmarshal(raw, &refused)
		switch {
		case refused.Error == "ExpiredToken":
			return ErrExpired
		// Chat asked for with an app password that does not allow it:
		// the account works for everything else, and is not broken.
		case refused.Error == "InvalidToken" && refused.Message == "Bad token method":
			return ErrNoMessages
		case refused.Error == "RecordNotFound":
			return fmt.Errorf("%w: %s", ErrNobody, refused.Message)
		case resp.StatusCode == http.StatusUnauthorized,
			refused.Error == "AuthenticationRequired", refused.Error == "InvalidToken", refused.Error == "AccountTakedown":
			return fmt.Errorf("%w: %s", ErrDenied, refused.Error)
		}
		return &Refused{Status: resp.StatusCode, Name: refused.Error, Message: refused.Message}
	}
	if into == nil {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	return nil
}

// The letters a record's name is written in, in the order they sort.
const tidLetters = "234567abcdefghijklmnopqrstuvwxyz"

var (
	tidMu   sync.Mutex
	tidLast int64
)

// NewTID is a new name for a record: the time, written so that names sort
// in the order they were made, as Bluesky's own are.
func NewTID() string {
	tidMu.Lock()
	now := time.Now().UnixMicro()
	if now <= tidLast {
		now = tidLast + 1
	}
	tidLast = now
	tidMu.Unlock()

	// 53 bits of time, 10 of which clock made it: thirteen letters of
	// five bits each, the first always small.
	value := uint64(now)<<10 | uint64(now%1024)
	name := make([]byte, 13)
	for i := 12; i >= 0; i-- {
		name[i] = tidLetters[value&31]
		value >>= 5
	}
	return string(name)
}
