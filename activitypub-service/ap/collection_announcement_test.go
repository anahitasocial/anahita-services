package ap

import (
	"strings"
	"testing"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/federation"
	"anahita-libs/site"
)

// The post that tells other servers of a collection (decision 55 of
// docs/plans/done/collections.md): what a server that shows no OrderedCollection
// shows. Its title in bold, escaped, so that a title is never markup; the
// description as any post's text; the page here, as a link; the hashtags as
// tags; the collection's own address as an object link (FEP-e232), by
// which an Anahita server knows the two are one; the cover as a picture;
// in the collection's language; public, to its author's followers.
func TestACollectionIsAnnouncedAsAPostThatLinksToIt(t *testing.T) {
	a := Addresses{Site: site.Addresses{Domain: "example.org", WebURL: "https://example.org", APIURL: "https://api.example.org"}}
	author := &entities.AnahitaNode{ID: 1, UUID: "u-naomi"}
	made := time.Date(2026, 12, 8, 9, 30, 0, 0, time.UTC)
	collection := &entities.AnahitaNode{
		ID:            200,
		UUID:          "u-200",
		Type:          constants.NodeMediumCollectionEntityType,
		Name:          "Ships <b>& stations</b>",
		Body:          "The ones we flew. #rocinante",
		Language:      "en",
		CoverFilename: "cover.jpg",
		CreatedAt:     made,
	}
	links := federation.Links{Hashtag: func(tag string) string { return "https://example.org/hashtags/" + tag }}

	sent := NewCollectionAnnouncement(a, collection, author, links)

	page := a.PostPage(collection)
	if sent.ID != a.CollectionAnnouncement("u-200") || sent.Type != "Note" || sent.URL != page {
		t.Errorf("id %q, type %q, url %q", sent.ID, sent.Type, sent.URL)
	}
	if sent.AttributedTo != a.Actor("u-naomi") ||
		len(sent.To) != 1 || sent.To[0] != Public ||
		len(sent.Cc) != 1 || sent.Cc[0] != a.Followers("u-naomi") {
		t.Errorf("from %q, to %v, cc %v", sent.AttributedTo, sent.To, sent.Cc)
	}
	if sent.Published != "2026-12-08T09:30:00Z" {
		t.Errorf("published %q", sent.Published)
	}

	if !strings.HasPrefix(sent.Content, "<p><strong>Ships &lt;b&gt;&amp; stations&lt;/b&gt;</strong></p>") {
		t.Errorf("the title is not first, bold and escaped: %s", sent.Content)
	}
	if strings.Contains(sent.Content, "<b>") {
		t.Errorf("the title's markup went out as markup: %s", sent.Content)
	}
	if !strings.Contains(sent.Content, "The ones we flew.") ||
		!strings.Contains(sent.Content, `href="https://example.org/hashtags/rocinante"`) {
		t.Errorf("the description is missing or not linked: %s", sent.Content)
	}
	if !strings.HasSuffix(sent.Content, `<p><a href="`+page+`">`+page+`</a></p>`) {
		t.Errorf("the page is not last, as a link: %s", sent.Content)
	}
	if sent.ContentMap["en"] != sent.Content || len(sent.ContentMap) != 1 {
		t.Errorf("content map %v", sent.ContentMap)
	}

	var hashtag, object *Tag
	for i := range sent.Tag {
		switch sent.Tag[i].Type {
		case "Hashtag":
			hashtag = &sent.Tag[i]
		case "Link":
			object = &sent.Tag[i]
		}
	}
	if hashtag == nil || hashtag.Href != "https://example.org/hashtags/rocinante" {
		t.Errorf("hashtag tag %+v", hashtag)
	}
	if object == nil || object.Href != a.Collection("u-200") || object.MediaType != ObjectLinkType {
		t.Errorf("object link %+v", object)
	}

	if len(sent.Attachment) != 1 ||
		sent.Attachment[0].Type != "Image" ||
		sent.Attachment[0].URL != a.Cover("u-200", "cover.jpg") ||
		sent.Attachment[0].MediaType != "image/jpeg" {
		t.Errorf("cover %+v", sent.Attachment)
	}
}

// A collection with no title, no language and no cover: no empty bold
// line, no content map, no picture; still its page and its object link.
func TestACollectionWithLittleIsStillAnnouncedWhole(t *testing.T) {
	a := Addresses{Site: site.Addresses{Domain: "example.org", WebURL: "https://example.org", APIURL: "https://api.example.org"}}
	collection := &entities.AnahitaNode{ID: 201, UUID: "u-201", Type: constants.NodeMediumCollectionEntityType, Language: "und"}
	sent := NewCollectionAnnouncement(a, collection, &entities.AnahitaNode{UUID: "u-naomi"}, federation.Links{})

	if strings.Contains(sent.Content, "<strong>") {
		t.Errorf("an empty title went out: %s", sent.Content)
	}
	if !strings.Contains(sent.Content, a.PostPage(collection)) {
		t.Errorf("no page: %s", sent.Content)
	}
	if sent.ContentMap != nil || sent.Attachment != nil || sent.Published != "" {
		t.Errorf("map %v, attachment %v, published %q", sent.ContentMap, sent.Attachment, sent.Published)
	}
	if len(sent.Tag) != 1 || sent.Tag[0].Type != "Link" || sent.Tag[0].Href != a.Collection("u-201") {
		t.Errorf("tags %+v", sent.Tag)
	}
}
