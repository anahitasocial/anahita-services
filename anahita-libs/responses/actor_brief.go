package responses

import (
	"anahita-libs/data/entities"
	"anahita-libs/domains"
)

// ActorBrief is an actor named beside something else: who invited, who was
// invited, what they were invited to. Enough to show a picture and a name
// and to lead to the profile, and nothing of the profile itself.
type ActorBrief struct {
	// Its id.
	ID int64 `json:"id"`
	// What kind of thing it is: `node.actor.<service>.person.v1`, `...group.v1`,
	// `...event.v1`, or a post's kind.
	Type string `json:"type"`
	// A profile's name, or a post's title where it has one.
	Name string `json:"name,omitempty"`
	// A profile's handle (`ana`, or `ana@mastodon.social` for somebody on
	// another server), or a hashtag's name.
	Alias string `json:"alias,omitempty"`
	// Whether the profile proved it holds a domain, by a TXT record.
	Verified bool `json:"verified,omitempty"`
	// The domain it proved, as people read it: in Unicode when each label
	// is in one script, in punycode otherwise.
	VerifiedDomain string `json:"verified_domain,omitempty"`
	// Its picture, in each size there is: `small`, `medium`, `large`,
	// `square`.
	Avatar map[string]Image `json:"avatar_urls,omitempty"`
}

// NewActorBrief maps a node to its picture and name.
func NewActorBrief(node *entities.AnahitaNode) *ActorBrief {
	if node == nil {
		return nil
	}

	brief := &ActorBrief{
		ID:       node.ID,
		Type:     node.Type,
		Name:     node.Name,
		Alias:    node.Alias,
		Verified: node.Verified,
	}
	brief.VerifiedDomain = verifiedDomain(node)

	if node.Avatar != nil {
		brief.Avatar = NewAvatar(node.Avatar)
	}

	return brief
}

// verifiedDomain is the domain a profile proved, as people read it; none
// unless it is verified.
func verifiedDomain(node *entities.AnahitaNode) string {
	if node == nil || !node.Verified {
		return ""
	}
	return domains.Display(node.VerifiedDomain)
}
