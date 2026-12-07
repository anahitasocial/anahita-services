package ap

import (
	"strings"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/federation"
)

// A collection of posts (roadmap row 66), as the specifications have one:
// an OrderedCollection of its posts' addresses, in order, with its title,
// its description, its cover, whose it is and its page here. Putting a
// post in or taking it out is an Add or a Remove with the collection as
// its target.

// PostCollection is a collection as other servers are sent it.
type PostCollection struct {
	Context      any      `json:"@context,omitempty"`
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	AttributedTo string   `json:"attributedTo"`
	Name         string   `json:"name,omitempty"`
	Summary      string   `json:"summary,omitempty"`
	Image        *Image   `json:"image,omitempty"`
	URL          string   `json:"url,omitempty"`
	Published    string   `json:"published,omitempty"`
	Updated      string   `json:"updated,omitempty"`
	To           []string `json:"to"`
	Cc           []string `json:"cc"`
	TotalItems   int      `json:"totalItems"`
	OrderedItems []string `json:"orderedItems"`
}

// NewPostCollection is a collection made here, open to everybody, its
// author's followers named as who it is for, holding these addresses.
func NewPostCollection(a Addresses, collection, author *entities.AnahitaNode, items []string, links federation.Links) *PostCollection {
	if items == nil {
		items = []string{}
	}
	sent := &PostCollection{
		ID:           a.Collection(collection.UUID),
		Type:         "OrderedCollection",
		AttributedTo: a.Actor(author.UUID),
		Name:         strings.TrimSpace(collection.Name),
		URL:          a.PostPage(collection),
		To:           []string{Public},
		Cc:           []string{a.Followers(author.UUID)},
		TotalItems:   len(items),
		OrderedItems: items,
	}
	if strings.TrimSpace(collection.Body) != "" {
		sent.Summary = federation.ToHTML(collection.Body, links).HTML
	}
	if collection.CoverFilename != "" {
		sent.Image = &Image{Type: "Image", MediaType: mediaType(collection.CoverFilename), URL: a.Cover(collection.UUID, collection.CoverFilename)}
	}
	if !collection.CreatedAt.IsZero() && collection.CreatedAt.Unix() > 0 {
		sent.Published = collection.CreatedAt.UTC().Format(time.RFC3339)
	}
	if collection.UpdatedAt.Sub(collection.CreatedAt) > time.Second {
		sent.Updated = collection.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return sent
}

// WithContext is the collection served on its own.
func (c *PostCollection) WithContext() *PostCollection {
	alone := *c
	alone.Context = contextActivityStreams
	return &alone
}

// NewCreateCollection says a collection was made.
func NewCreateCollection(a Addresses, collection *PostCollection, uuid string) *Posted {
	return &Posted{
		Context: contextActivityStreams, ID: a.CollectionCreate(uuid), Type: "Create",
		Actor: collection.AttributedTo, Published: collection.Published, To: collection.To, Cc: collection.Cc, Object: collection,
	}
}

// NewUpdateCollection says a collection was changed: its title, its
// description, its cover, or what is in it.
func NewUpdateCollection(id string, collection *PostCollection, when string) *Posted {
	return &Posted{
		Context: contextActivityStreams, ID: id, Type: "Update",
		Actor: collection.AttributedTo, Published: when, To: collection.To, Cc: collection.Cc, Object: collection,
	}
}

// Targeted is an Add or a Remove: a post put in a collection, or taken
// out, the collection its target.
type Targeted struct {
	Context any      `json:"@context"`
	ID      string   `json:"id"`
	Type    string   `json:"type"`
	Actor   string   `json:"actor"`
	To      []string `json:"to"`
	Cc      []string `json:"cc,omitempty"`
	Object  string   `json:"object"`
	Target  string   `json:"target"`
}

// NewAdd says a post was put in a collection.
func NewAdd(id, actor, post, collection string, cc []string) *Targeted {
	return &Targeted{Context: contextActivityStreams, ID: id, Type: "Add", Actor: actor, To: []string{Public}, Cc: cc, Object: post, Target: collection}
}

// NewRemove says a post was taken out of a collection.
func NewRemove(id, actor, post, collection string, cc []string) *Targeted {
	return &Targeted{Context: contextActivityStreams, ID: id, Type: "Remove", Actor: actor, To: []string{Public}, Cc: cc, Object: post, Target: collection}
}
