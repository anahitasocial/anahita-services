package ap

import (
	"anahita-libs/constants"
	"html"
	"path"
	"strings"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/federation"
)

// NewActor describes a person, a channel or a group here to another server: a
// Person, an Organization, which is what a channel's feed is to Mastodon, or a
// Group (roadmap row 73). Not a Service, which Mastodon marks as automated: its
// administrators answer as it (docs/plans/done/channel.md).
//
// The caller has decided that they may be described at all. Nothing here is
// more than their public profile already shows a visitor: a name, what they
// say of themselves, their pictures.
func NewActor(a Addresses, person *entities.AnahitaNode, publicKeyPEM string) *Actor {
	uuid := person.UUID

	actor := &Actor{
		Context:           actorContext,
		ID:                a.Actor(uuid),
		Type:              actorType(person),
		PreferredUsername: person.Alias,
		Name:              person.Name,
		URL:               a.Profile(person.Alias),
		Inbox:             a.Inbox(uuid),
		Outbox:            a.Outbox(uuid),
		Followers:         a.Followers(uuid),
		Following:         a.Following(uuid),
		Endpoints:         &Endpoints{SharedInbox: a.SharedInbox()},
		PublicKey: PublicKey{
			ID:           a.Key(uuid),
			Owner:        a.Actor(uuid),
			PublicKeyPem: publicKeyPEM,
		},
		// Never for a person or a channel: only a profile that is open to
		// everybody is on the fediverse, and such a profile is followed by
		// whoever chooses to, here as from elsewhere. Always for a group,
		// which has rules: a follow is a request until its admins answer it.
		ManuallyApprovesFollowers: person.Type == constants.NodeActorGroupEntityType,
		Discoverable:              true,
		Indexable:                 true,
	}

	if person.Body != "" {
		actor.Summary = federation.ToHTML(person.Body, federation.Links{Hashtag: a.Hashtag}).HTML
	}
	if !person.CreatedAt.IsZero() && person.CreatedAt.Unix() > 0 {
		actor.Published = person.CreatedAt.UTC().Format(time.RFC3339)
	}
	if person.AvatarFilename != "" {
		actor.Icon = &Image{Type: "Image", MediaType: mediaType(person.AvatarFilename), URL: a.Avatar(uuid, person.AvatarFilename)}
	}
	if person.CoverFilename != "" {
		actor.Image = &Image{Type: "Image", MediaType: mediaType(person.CoverFilename), URL: a.Cover(uuid, person.CoverFilename)}
	}
	if link := domainLink(person); link != nil {
		actor.Attachment = []ProfileLink{*link}
	}

	return actor
}

// domainLink is the domain a profile proved, as a link on its profile
// (roadmap row 63 of anahita-web). Mastodon ticks it once the site links
// back to the profile with rel="me", which it checks only of a link whose
// text is its address, on a host in ASCII: the domain is kept in punycode.
func domainLink(node *entities.AnahitaNode) *ProfileLink {
	if !node.Verified || node.VerifiedDomain == "" {
		return nil
	}
	address := html.EscapeString("https://" + node.VerifiedDomain)
	return &ProfileLink{
		Type:  "PropertyValue",
		Name:  "Website",
		Value: `<a href="` + address + `" rel="me nofollow noopener noreferrer" target="_blank">` + address + `</a>`,
	}
}

func actorType(node *entities.AnahitaNode) string {
	switch node.Type {
	case constants.NodeActorChannelEntityType:
		return "Organization"
	case constants.NodeActorGroupEntityType:
		return "Group"
	}
	return "Person"
}

// NewInstanceActor describes the installation itself: who signs what it
// asks of other servers in nobody's name.
func NewInstanceActor(a Addresses, publicKeyPEM string) *Actor {
	return &Actor{
		Context:           actorContext,
		ID:                a.Instance(),
		Type:              "Application",
		PreferredUsername: a.Site.Domain,
		Name:              a.Site.Domain,
		URL:               a.Site.WebURL,
		Inbox:             a.SharedInbox(),
		Outbox:            a.Instance() + "/outbox",
		Followers:         a.Instance() + "/followers",
		Following:         a.Instance() + "/following",
		Endpoints:         &Endpoints{SharedInbox: a.SharedInbox()},
		PublicKey: PublicKey{
			ID:           a.InstanceKey(),
			Owner:        a.Instance(),
			PublicKeyPem: publicKeyPEM,
		},
		ManuallyApprovesFollowers: true,
	}
}

// mediaType is what kind of picture a stored name says it is.
func mediaType(filename string) string {
	switch strings.ToLower(path.Ext(filename)) {
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	}
	return "image/jpeg"
}
