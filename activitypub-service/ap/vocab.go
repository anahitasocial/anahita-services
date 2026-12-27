// Package ap is ActivityPub as this service speaks it: the few shapes that
// are sent and read, written out as they are on the wire.
//
// Not a library for ActivityStreams in general. That vocabulary is large and
// open-ended, and a server needs a small, fixed part of it; what is here is
// that part, and anything else that arrives is ignored.
package ap

const (
	// The type a server asks for and is answered in.
	ContentType = "application/activity+json; charset=utf-8"
	// The type of a WebFinger answer.
	JRDContentType = "application/jrd+json; charset=utf-8"

	// The collection that means everybody.
	Public = "https://www.w3.org/ns/activitystreams#Public"

	contextActivityStreams = "https://www.w3.org/ns/activitystreams"
	contextSecurity        = "https://w3id.org/security/v1"
)

// noteContext is what the words in a post mean: ActivityStreams, and
// sensitive, which is not in its context though every server reads it
// (roadmap row 122), declared as Mastodon declares it.
// NoteContext is what a post's JSON-LD names, for one made outside this
// package.
func NoteContext() any { return noteContext }

var noteContext = []any{
	contextActivityStreams,
	map[string]any{
		"sensitive": "as:sensitive",
		// Quotes and who may make them (FEP-044f, roadmap row 156), as
		// Mastodon declares them.
		"gts":                "https://gotosocial.org/ns#",
		"interactionPolicy":  map[string]string{"@id": "gts:interactionPolicy", "@type": "@id"},
		"canQuote":           map[string]string{"@id": "gts:canQuote", "@type": "@id"},
		"automaticApproval":  map[string]string{"@id": "gts:automaticApproval", "@type": "@id"},
		"quote":              map[string]string{"@id": "https://w3id.org/fep/044f#quote", "@type": "@id"},
		"quoteAuthorization": map[string]string{"@id": "https://w3id.org/fep/044f#quoteAuthorization", "@type": "@id"},
		"quoteUri":           "http://fedibird.com/ns#quoteUri",
		"_misskey_quote":     "https://misskey-hub.net/ns#_misskey_quote",
		// How a picture was taken (exif.go), as Pixelfed declares it.
		"exifData":      exifContext["exifData"],
		"PropertyValue": exifContext["PropertyValue"],
		"value":         exifContext["value"],
		// A video's captions or subtitles, as PeerTube declares them
		// (captions.go).
		"sc":               "http://schema.org/",
		"subtitleLanguage": "sc:subtitleLanguage",
		"identifier":       "sc:identifier",
		// Where a picture's subject is, as Mastodon declares it.
		"toot":       "http://joinmastodon.org/ns#",
		"focalPoint": map[string]string{"@container": "@list", "@id": "toot:focalPoint"},
	},
}

// quoteContext is what the words of a quote's stamp, request and answer
// mean (FEP-044f).
var quoteContext = []any{
	contextActivityStreams,
	map[string]any{
		"QuoteAuthorization": "https://w3id.org/fep/044f#QuoteAuthorization",
		"QuoteRequest":       "https://w3id.org/fep/044f#QuoteRequest",
		"gts":                "https://gotosocial.org/ns#",
		"interactingObject":  map[string]string{"@id": "gts:interactingObject", "@type": "@id"},
		"interactionTarget":  map[string]string{"@id": "gts:interactionTarget", "@type": "@id"},
		"quote":              map[string]string{"@id": "https://w3id.org/fep/044f#quote", "@type": "@id"},
	},
}

// actorContext is what the words in a person's description mean. The last
// part names the two that are Mastodon's and that every server has since
// come to read.
var actorContext = []any{
	contextActivityStreams,
	contextSecurity,
	map[string]any{
		"toot":                      "http://joinmastodon.org/ns#",
		"manuallyApprovesFollowers": "as:manuallyApprovesFollowers",
		"discoverable":              "toot:discoverable",
		"indexable":                 "toot:indexable",
		// As Mastodon declares them: each an address.
		"alsoKnownAs": map[string]string{"@id": "as:alsoKnownAs", "@type": "@id"},
		"movedTo":     map[string]string{"@id": "as:movedTo", "@type": "@id"},
		// A profile's links, as Mastodon declares them.
		"schema":        "http://schema.org#",
		"PropertyValue": "schema:PropertyValue",
		"value":         "schema:value",
		// Multikeys (FEP-521a), in the terms of the security vocabulary.
		"Multikey":           "sec:Multikey",
		"assertionMethod":    map[string]string{"@id": "sec:assertionMethod", "@type": "@id", "@container": "@set"},
		"controller":         map[string]string{"@id": "sec:controller", "@type": "@id"},
		"publicKeyMultibase": "sec:publicKeyMultibase",
		// A group's moderators, and whether only they post in it, as Lemmy
		// declares them (roadmap row 73).
		"lemmy":                   "https://join-lemmy.org/ns#",
		"moderators":              map[string]string{"@id": "lemmy:moderators", "@type": "@id"},
		"postingRestrictedToMods": "lemmy:postingRestrictedToMods",
	},
}

// Actor is somebody, as they are described to another server.
type Actor struct {
	Context           any    `json:"@context,omitempty"`
	ID                string `json:"id"`
	Type              string `json:"type"`
	PreferredUsername string `json:"preferredUsername"`
	// Always said, empty or not: Pixelfed takes a profile's Update only
	// with both in it.
	Name      string     `json:"name"`
	Summary   string     `json:"summary"`
	URL       string     `json:"url,omitempty"`
	Inbox     string     `json:"inbox"`
	Outbox    string     `json:"outbox"`
	Followers string     `json:"followers"`
	Following string     `json:"following"`
	Endpoints *Endpoints `json:"endpoints,omitempty"`
	PublicKey PublicKey  `json:"publicKey"`
	Icon      *Image     `json:"icon,omitempty"`
	Image     *Image     `json:"image,omitempty"`
	Published string     `json:"published,omitempty"`
	// Whether a follow waits to be approved.
	ManuallyApprovesFollowers bool `json:"manuallyApprovesFollowers"`
	// Whether other servers may list them, and find them in search: their
	// own choices.
	Discoverable bool `json:"discoverable"`
	Indexable    bool `json:"indexable"`
	// The old accounts they also are, and the account they moved to
	// (roadmap row 124, part 3).
	AlsoKnownAs []string `json:"alsoKnownAs,omitempty"`
	MovedTo     string   `json:"movedTo,omitempty"`
	// The links on a profile: its verified domain (roadmap row 63 of
	// anahita-web).
	Attachment []ProfileLink `json:"attachment,omitempty"`
	// Their other keys, as Multikeys (FEP-521a): ML-DSA-44, post-quantum,
	// beside the RSA key in publicKey (roadmap row 196).
	AssertionMethod []Multikey `json:"assertionMethod,omitempty"`
	// A group's moderators, its admins who are on the fediverse, by the
	// address of their collection: `moderators`, which Pixelfed reads, and
	// `attributedTo`, which Lemmy reads (roadmap row 73). And whether only
	// they post in it.
	Moderators              string `json:"moderators,omitempty"`
	AttributedTo            string `json:"attributedTo,omitempty"`
	PostingRestrictedToMods bool   `json:"postingRestrictedToMods,omitempty"`
}

// Multikey is a public key as FEP-521a and W3C Controlled Identifiers
// publish it: its kind in the multicodec prefix of publicKeyMultibase.
type Multikey struct {
	ID                 string `json:"id"`
	Type               string `json:"type"`
	Controller         string `json:"controller"`
	PublicKeyMultibase string `json:"publicKeyMultibase"`
}

// ProfileLink is one of a profile's links, as Mastodon sends them: a
// name, and the link as HTML.
type ProfileLink struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Endpoints struct {
	SharedInbox string `json:"sharedInbox,omitempty"`
}

type PublicKey struct {
	ID           string `json:"id"`
	Owner        string `json:"owner"`
	PublicKeyPem string `json:"publicKeyPem"`
}

type Image struct {
	Type      string `json:"type"`
	MediaType string `json:"mediaType,omitempty"`
	URL       string `json:"url"`
}

// Collection is a list said only by how long it is: who follows somebody
// is theirs to know, and how many is all that is told. Inside a post, as
// its likes and shares, it has no context of its own.
type Collection struct {
	Context    any    `json:"@context,omitempty"`
	ID         string `json:"id"`
	Type       string `json:"type"`
	TotalItems int64  `json:"totalItems"`
}

// Members is a short list named in full: a group's moderators.
type Members struct {
	Context      any      `json:"@context"`
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	TotalItems   int      `json:"totalItems"`
	OrderedItems []string `json:"orderedItems"`
}

// NewMembers is a list of these, by their addresses.
func NewMembers(id string, addresses []string) *Members {
	if addresses == nil {
		addresses = []string{}
	}
	return &Members{Context: contextActivityStreams, ID: id, Type: "OrderedCollection", TotalItems: len(addresses), OrderedItems: addresses}
}

// NewCollection is a list of so many, with none of them named.
func NewCollection(id string, total int64) *Collection {
	if total < 0 {
		total = 0
	}
	return &Collection{Context: contextActivityStreams, ID: id, Type: "OrderedCollection", TotalItems: total}
}

// NewCount is a count inside a post: how many like it, or have reposted
// it, as Mastodon sends its own and reads another server's.
func NewCount(id string, total int64) *Collection {
	if total < 0 {
		total = 0
	}
	return &Collection{ID: id, Type: "Collection", TotalItems: total}
}

// WithContext is a count served at its own address.
func (c *Collection) WithContext() *Collection {
	c.Context = contextActivityStreams
	return c
}

// JRD is a WebFinger answer: who a handle is, and where they are.
type JRD struct {
	Subject string    `json:"subject"`
	Aliases []string  `json:"aliases,omitempty"`
	Links   []JRDLink `json:"links"`
}

type JRDLink struct {
	Rel  string `json:"rel"`
	Type string `json:"type,omitempty"`
	Href string `json:"href,omitempty"`
	// An address with a place to fill: where somebody is sent to act on
	// something from elsewhere (roadmap row 134).
	Template string `json:"template,omitempty"`
}

// Where people here are sent from a page elsewhere, to follow somebody or
// act on a post there (roadmap row 134): OStatus's subscribe, which
// Mastodon and Pixelfed publish, and FEP-3b86's intents.
const (
	RelSubscribe    = "http://ostatus.org/schema/1.0/subscribe"
	RelIntentObject = "https://w3id.org/fep/3b86/Object"
	RelIntentFollow = "https://w3id.org/fep/3b86/Follow"
)
