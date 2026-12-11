// Package remote is somebody on another server: reading who they are, and
// deciding whether to believe it.
package remote

import (
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"activitypub/keys"
	"activitypub/multikey"

	"anahita-libs/federation"
)

// Fetcher is what reads from other servers.
type Fetcher interface {
	Object(ctx context.Context, address string, into any) (string, error)
	JSON(ctx context.Context, address string, into any) (string, error)
}

// Actor is somebody on another server, as far as they are believed.
type Actor struct {
	// ID is their address: what they are called between servers.
	ID string
	// Domain is the server their address is on.
	Domain string
	// Handle is what they are called by people: alice@mastodon.example.
	Handle   string
	Username string
	Name     string
	// Bio is what they say of themselves, as Markdown that is safe to keep.
	Bio string
	// Page is where they are looked at, on their own server.
	Page        string
	Inbox       string
	SharedInbox string
	// Outbox is where what they have posted is listed, or "".
	Outbox string
	// PostCollections is where their collections of posts are listed, as
	// Pixelfed lists them (`postCollections`), or "" (roadmap row 66).
	PostCollections string
	// KeyID and PublicKeyPEM are the key they sign with.
	KeyID        string
	PublicKeyPEM string
	// Multikeys are the other keys they publish (FEP-521a), in
	// `assertionMethod` and `authentication`, by their ids: Ed25519,
	// ML-DSA-44 and others, which they may sign requests with (RFC 9421).
	Multikeys map[string]crypto.PublicKey
	// Icon is the address of their avatar there, and Header of the wide
	// picture across the top of their profile. "" for none.
	Icon   string
	Header string
	// Locked says a follow of theirs waits to be approved.
	Locked bool
	// Discoverable is whether they chose to be found and listed
	// (`discoverable`, "Feature profile and posts in discovery algorithms"
	// on Mastodon): listed on Explore and the People page here only when
	// they did (roadmap row 185 of anahita-web).
	Discoverable bool
	// Group is whether they are a group (a `Group`, roadmap row 73), kept
	// as a group and not as a person. Read from any of the types they list.
	Group bool
	// RestrictedToMods says only a group's moderators post in it
	// (`postingRestrictedToMods`, Lemmy's and Pixelfed's).
	RestrictedToMods bool
	// AlsoKnownAs is the other accounts they say they hold
	// (`alsoKnownAs`): what a Move to them from one of those is checked
	// against.
	AlsoKnownAs []string
}

var (
	ErrNotAPerson = errors.New("what is at that address is not somebody who can be followed")
	ErrNotTheirs  = errors.New("the description is not of who it was asked of")
	ErrNoSuchOne  = errors.New("nobody is found by that name")
)

const (
	nameMax = 255
	bioMax  = 5000
)

// The kinds of actor that are kept as a person: somebody, or something that
// posts as somebody would (a bot, an organisation's account).
var personLike = map[string]bool{"Person": true, "Service": true, "Application": true, "Organization": true}

// groupType is the kind of actor that is kept as a group: a community whose
// posts its members write and it repeats (FEP-1b12, as Lemmy, Pixelfed and
// NodeBB send it). Read from any of the types an actor lists.
const groupType = "Group"

// wire is a description as it arrives. Fields that servers send as one
// thing or as several are kept raw and read leniently.
type wire struct {
	ID                string          `json:"id"`
	Type              json.RawMessage `json:"type"`
	PreferredUsername string          `json:"preferredUsername"`
	Name              string          `json:"name"`
	Summary           string          `json:"summary"`
	// What is listed beside their name and their words: custom emoji.
	Tag    json.RawMessage `json:"tag"`
	URL    json.RawMessage `json:"url"`
	Inbox  string          `json:"inbox"`
	Outbox string          `json:"outbox"`
	// Their collections of posts, listed (Pixelfed's).
	PostCollections string `json:"postCollections"`
	Endpoints       struct {
		SharedInbox string `json:"sharedInbox"`
	} `json:"endpoints"`
	PublicKey struct {
		ID           string `json:"id"`
		Owner        string `json:"owner"`
		PublicKeyPem string `json:"publicKeyPem"`
	} `json:"publicKey"`
	Icon                      json.RawMessage `json:"icon"`
	Image                     json.RawMessage `json:"image"`
	ManuallyApprovesFollowers bool            `json:"manuallyApprovesFollowers"`
	Discoverable              bool            `json:"discoverable"`
	PostingRestrictedToMods   bool            `json:"postingRestrictedToMods"`
	AlsoKnownAs               json.RawMessage `json:"alsoKnownAs"`
	// Their other keys, as Multikeys (FEP-521a).
	AssertionMethod json.RawMessage `json:"assertionMethod"`
	Authentication  json.RawMessage `json:"authentication"`
}

// Fetch reads who is at an address, and believes only what that server may
// say.
//
// WHAT IS CHECKED, AND WHY. Anybody can run a server and have it say
// anything, so a description is believed only about its own server:
//   - the address it gives for itself is the one it was fetched from, or on
//     the same server: a server cannot describe somebody on another;
//   - its key is its own: named under its own address, on its own server;
//   - its inbox is an https address, so nothing is ever sent in the clear;
//   - it is not one of ours: nothing from outside is believed about this
//     installation.
func Fetch(ctx context.Context, fetcher Fetcher, address string, isOurs func(string) bool) (*Actor, error) {
	if isOurs(address) {
		return nil, ErrNotTheirs
	}

	var w wire
	from, err := fetcher.Object(ctx, address, &w)
	if err != nil {
		return nil, err
	}
	return read(&w, from, isOurs)
}

func read(w *wire, from string, isOurs func(string) bool) (*Actor, error) {
	id, err := httpsURL(w.ID)
	if err != nil || isOurs(w.ID) {
		return nil, ErrNotTheirs
	}
	source, err := httpsURL(from)
	if err != nil || !strings.EqualFold(id.Host, source.Host) {
		return nil, fmt.Errorf("%w: %s says it is %s", ErrNotTheirs, from, w.ID)
	}

	group := hasType(w.Type, groupType)
	if !group && !personLike[firstString(w.Type)] {
		return nil, ErrNotAPerson
	}

	username := strings.TrimSpace(w.PreferredUsername)
	if username == "" || len(username) > 100 || strings.ContainsAny(username, "@/ \t\n") {
		return nil, ErrNotAPerson
	}

	inbox, err := httpsURL(w.Inbox)
	if err != nil || isOurs(w.Inbox) {
		return nil, fmt.Errorf("%w: no inbox that can be written to", ErrNotAPerson)
	}

	keyID, err := httpsURL(w.PublicKey.ID)
	if err != nil || !strings.EqualFold(keyID.Host, id.Host) || w.PublicKey.Owner != w.ID {
		return nil, fmt.Errorf("%w: the key is not their own", ErrNotTheirs)
	}
	if _, err := keys.ParsePublic(w.PublicKey.PublicKeyPem); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotAPerson, err)
	}

	actor := &Actor{
		ID:           w.ID,
		Domain:       strings.ToLower(id.Host),
		Username:     username,
		Handle:       strings.ToLower(username) + "@" + strings.ToLower(id.Host),
		Name:         cut(strings.TrimSpace(federation.WithoutCustomEmoji(w.Name, w.Tag)), nameMax),
		Bio:          cut(federation.WithoutCustomEmoji(federation.ToMarkdown(w.Summary), w.Tag), bioMax),
		Inbox:        inbox.String(),
		KeyID:        w.PublicKey.ID,
		PublicKeyPEM: w.PublicKey.PublicKeyPem,
		Locked:       w.ManuallyApprovesFollowers,
		Discoverable: w.Discoverable,
		Group:        group,
		// Only a group's: a person posts as they please.
		RestrictedToMods: group && w.PostingRestrictedToMods,
	}
	if actor.Name == "" {
		actor.Name = username
	}

	if shared, err := httpsURL(w.Endpoints.SharedInbox); err == nil && !isOurs(w.Endpoints.SharedInbox) {
		actor.SharedInbox = shared.String()
	}
	// Only on their own server: it is fetched, signed, in their name's wake.
	if outbox, err := httpsURL(w.Outbox); err == nil && strings.EqualFold(outbox.Host, id.Host) {
		actor.Outbox = outbox.String()
	}
	if listed, err := httpsURL(w.PostCollections); err == nil && strings.EqualFold(listed.Host, id.Host) {
		actor.PostCollections = listed.String()
	}
	if page, err := httpsURL(firstString(w.URL)); err == nil {
		actor.Page = page.String()
	}
	if icon, err := httpsURL(firstURL(w.Icon)); err == nil {
		actor.Icon = icon.String()
	}
	if header, err := httpsURL(firstURL(w.Image)); err == nil {
		actor.Header = header.String()
	}
	actor.AlsoKnownAs = addresses(w.AlsoKnownAs)
	actor.Multikeys = multikeys(w.ID, id.Host, w.AssertionMethod, w.Authentication)

	return actor, nil
}

// Key is their key of that id: the one in `publicKey`, or one of their
// Multikeys; nil when they have none of that id.
func (a *Actor) Key(keyID string) crypto.PublicKey {
	if keyID == a.KeyID {
		if key, err := keys.ParsePublic(a.PublicKeyPEM); err == nil {
			return key
		}
		return nil
	}
	return a.Multikeys[keyID]
}

// multikeysMax is how many of somebody's Multikeys are read: a few kinds of
// key, and old ones beside new, not a list to be flooded with.
const multikeysMax = 10

// multikeys reads the Multikeys in `assertionMethod` and `authentication`:
// each one theirs (its `controller` is them) and named on their own server.
// A key given by its address alone, a kind that is not read, or one that
// cannot be read is passed over.
func multikeys(owner, host string, fields ...json.RawMessage) map[string]crypto.PublicKey {
	found := map[string]crypto.PublicKey{}
	for _, raw := range fields {
		var many []json.RawMessage
		if len(raw) > 0 && raw[0] == '[' {
			if json.Unmarshal(raw, &many) != nil {
				continue
			}
		} else if len(raw) > 0 {
			many = []json.RawMessage{raw}
		}
		for _, one := range many {
			if len(found) == multikeysMax {
				return found
			}
			var key struct {
				ID                 string          `json:"id"`
				Type               json.RawMessage `json:"type"`
				Controller         string          `json:"controller"`
				PublicKeyMultibase string          `json:"publicKeyMultibase"`
			}
			if json.Unmarshal(one, &key) != nil || firstString(key.Type) != "Multikey" || key.Controller != owner {
				continue
			}
			if address, err := httpsURL(key.ID); err != nil || !strings.EqualFold(address.Host, host) {
				continue
			}
			if _, seen := found[key.ID]; seen {
				continue
			}
			if public, err := multikey.Decode(key.PublicKeyMultibase); err == nil {
				found[key.ID] = public
			}
		}
	}
	if len(found) == 0 {
		return nil
	}
	return found
}

// KeyOwner finds whose a key is, from the key's own address.
//
// A request names the key it was signed with, not who signed it. Most
// servers name a key as their owner's address with a fragment
// (…/users/alice#main-key), and fetching that fetches the owner. Some give
// the key an address of its own (…/users/alice/main-key), which answers
// with the key and says whose it is: its `owner`, or its `controller` for a
// Multikey (FEP-521a). Either way the owner must be on the
// key's own server: a server cannot lend its users' names to another's key.
func KeyOwner(ctx context.Context, fetcher Fetcher, keyID string) (string, error) {
	key, err := httpsURL(keyID)
	if err != nil {
		return "", ErrNotTheirs
	}

	var found struct {
		ID         string `json:"id"`
		Owner      string `json:"owner"`
		Controller string `json:"controller"`
		PublicKey  struct {
			Owner string `json:"owner"`
		} `json:"publicKey"`
	}
	if _, err := fetcher.Object(ctx, keyID, &found); err != nil {
		return "", err
	}

	owner := found.PublicKey.Owner
	if owner == "" {
		owner = found.Owner
	}
	if owner == "" {
		owner = found.Controller
	}
	if owner == "" {
		owner = found.ID
	}

	parsed, err := httpsURL(owner)
	if err != nil || !strings.EqualFold(parsed.Host, key.Host) {
		return "", fmt.Errorf("%w: the key at %s is said to be %s's", ErrNotTheirs, keyID, owner)
	}
	return owner, nil
}

// jrd is a WebFinger answer.
type jrd struct {
	Subject string `json:"subject"`
	Links   []struct {
		Rel      string `json:"rel"`
		Type     string `json:"type"`
		Href     string `json:"href"`
		Template string `json:"template"`
	} `json:"links"`
}

// Where a server sends its own people to act on something from elsewhere
// (roadmap row 134): FEP-3b86's intents, and OStatus's subscribe, which
// came before them. Each template has a place for the thing's address.
const (
	intentFollow = "https://w3id.org/fep/3b86/Follow"
	intentObject = "https://w3id.org/fep/3b86/Object"
	subscribe    = "http://ostatus.org/schema/1.0/subscribe"
)

// Intent is the page on somebody's own server where they act on the thing
// at `address`: follow it, when `follow`, or answer, like or repost it.
// FEP-3b86's intent first, as it advises, then OStatus's subscribe; "" and
// no error when their server publishes neither. Only an https page.
func Intent(ctx context.Context, fetcher Fetcher, username, host, address string, follow bool) (string, error) {
	if username == "" || host == "" {
		return "", ErrNoSuchOne
	}
	query := url.Values{"resource": {"acct:" + strings.ToLower(username) + "@" + strings.ToLower(host)}}
	var found jrd
	if _, err := fetcher.JSON(ctx, "https://"+host+"/.well-known/webfinger?"+query.Encode(), &found); err != nil {
		return "", err
	}

	templates := map[string]string{}
	for _, link := range found.Links {
		if link.Template != "" {
			templates[link.Rel] = link.Template
		}
	}
	wanted := []string{intentObject, subscribe}
	if follow {
		wanted = []string{intentFollow, intentObject, subscribe}
	}
	for _, rel := range wanted {
		template := templates[rel]
		if template == "" {
			continue
		}
		filled := strings.NewReplacer(
			"{uri}", url.QueryEscape(address),
			"{object}", url.QueryEscape(address),
		).Replace(template)
		if page, err := httpsURL(filled); err == nil && page.Host != "" {
			return filled, nil
		}
	}
	return "", nil
}

// Resolve finds where a handle points: alice@mastodon.example to the
// address of her description.
func Resolve(ctx context.Context, fetcher Fetcher, username, host string) (string, error) {
	if username == "" || host == "" {
		return "", ErrNoSuchOne
	}

	// Asked in lower case, as every server keeps and compares them.
	query := url.Values{"resource": {"acct:" + strings.ToLower(username) + "@" + strings.ToLower(host)}}
	var found jrd
	if _, err := fetcher.JSON(ctx, "https://"+host+"/.well-known/webfinger?"+query.Encode(), &found); err != nil {
		return "", err
	}

	for _, link := range found.Links {
		if link.Rel != "self" || !strings.Contains(link.Type, "activity+json") && !strings.Contains(link.Type, "ld+json") {
			continue
		}
		if _, err := httpsURL(link.Href); err == nil {
			return link.Href, nil
		}
	}
	return "", ErrNoSuchOne
}

// Lookup finds somebody by their handle, and settles what they are called.
//
// The handle people use and the server a person's address is on need not
// be the same: ana@example.org may live at api.example.org, as people here
// do. A handle is believed when asking its domain who that is leads to this
// very person. Otherwise they are called by the server they are on.
func Lookup(ctx context.Context, fetcher Fetcher, username, host string, isOurs func(string) bool) (*Actor, error) {
	address, err := Resolve(ctx, fetcher, username, host)
	if err != nil {
		return nil, err
	}

	actor, err := Fetch(ctx, fetcher, address, isOurs)
	if err != nil {
		return nil, err
	}

	// The handle that was asked for led here, so it is theirs, as long as
	// the name in it is the one they go by.
	if strings.EqualFold(actor.Username, username) {
		actor.Handle = strings.ToLower(username) + "@" + strings.ToLower(host)
	}
	return actor, nil
}

func httpsURL(address string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return nil, errors.New("not an https address")
	}
	return parsed, nil
}

// firstString reads a value sent as a string, or as a list whose first
// string is wanted, or as an object with an href.
func firstString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one
	}
	var object struct {
		Href string `json:"href"`
	}
	if json.Unmarshal(raw, &object) == nil && object.Href != "" {
		return object.Href
	}
	var many []json.RawMessage
	if json.Unmarshal(raw, &many) == nil {
		for _, item := range many {
			if found := firstString(item); found != "" {
				return found
			}
		}
	}
	return ""
}

// hasType says whether a type is among those an actor lists. A type is one
// word, or a list of them (`["Group", "Page"]`); sent as one thing or the
// other, or as an object, the same.
func hasType(raw json.RawMessage, want string) bool {
	if len(raw) == 0 {
		return false
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one == want
	}
	var many []json.RawMessage
	if json.Unmarshal(raw, &many) == nil {
		for _, item := range many {
			if hasType(item, want) {
				return true
			}
		}
	}
	return false
}

// firstURL reads the address of a picture, sent as an object with a url, a
// list of them, or a bare address.
func firstURL(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var object struct {
		URL json.RawMessage `json:"url"`
	}
	if json.Unmarshal(raw, &object) == nil && len(object.URL) > 0 {
		return firstString(object.URL)
	}
	var many []json.RawMessage
	if json.Unmarshal(raw, &many) == nil {
		for _, item := range many {
			if found := firstURL(item); found != "" {
				return found
			}
		}
		return ""
	}
	return firstString(raw)
}

// cut is a text no longer than so many characters.
// addresses reads a field that is one address or several, each an address
// or something with an id, as alsoKnownAs is sent. Only https addresses
// are kept, at most twenty.
func addresses(raw json.RawMessage) []string {
	var many []json.RawMessage
	if len(raw) > 0 && raw[0] == '[' {
		if json.Unmarshal(raw, &many) != nil {
			return nil
		}
	} else if len(raw) > 0 {
		many = []json.RawMessage{raw}
	}
	var found []string
	for _, one := range many {
		var address string
		if json.Unmarshal(one, &address) != nil {
			var object struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(one, &object) != nil {
				continue
			}
			address = object.ID
		}
		if u, err := httpsURL(address); err == nil && len(found) < 20 {
			found = append(found, u.String())
		}
	}
	return found
}

func cut(text string, max int) string {
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max])
}
