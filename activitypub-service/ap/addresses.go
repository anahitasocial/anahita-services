package ap

import (
	"fmt"
	"net/url"
	"strings"

	"anahita-libs/data/entities"
	"anahita-libs/posts"
	"anahita-libs/site"
)

// Addresses is where things are, as other servers are told.
//
// EVERY ONE OF THESE IS KEPT BY WHOEVER IS TOLD IT, for good. A person is
// their address: change what this makes for somebody and they are somebody
// else to every server that knew them, with no followers. So they are made
// of the node's UUID, which never changes, and never of a username, which
// can; and they are made here and nowhere else.
type Addresses struct {
	Site site.Addresses
}

// Actor is a person's own address: what they are called between servers.
func (a Addresses) Actor(uuid string) string { return a.Site.ActorID(uuid) }

func (a Addresses) Inbox(uuid string) string     { return a.Actor(uuid) + "/inbox" }
func (a Addresses) Outbox(uuid string) string    { return a.Actor(uuid) + "/outbox" }
func (a Addresses) Followers(uuid string) string { return a.Actor(uuid) + "/followers" }
func (a Addresses) Following(uuid string) string { return a.Actor(uuid) + "/following" }

// Moderators is where a group here lists its moderators (roadmap row 73).
func (a Addresses) Moderators(uuid string) string { return a.Actor(uuid) + "/moderators" }

// Activity is the address of something this installation did: an Accept,
// a Follow. Named by a UUID made for it.
func (a Addresses) Activity(uuid string) string { return a.Site.API("/ap/activities/" + uuid) }

// Note is the address of a post made here, and NoteCreate of its having
// been posted. Made of the post's UUID, like a person's.
func (a Addresses) Note(uuid string) string       { return a.Site.NoteID(uuid) }
func (a Addresses) NoteCreate(uuid string) string { return a.Note(uuid) + "/activity" }

// NoteLikes and NoteShares are where a post here says how many like it and
// how many have reposted it, and never who.
func (a Addresses) NoteLikes(uuid string) string  { return a.Note(uuid) + "/likes" }
func (a Addresses) NoteShares(uuid string) string { return a.Note(uuid) + "/shares" }

// Collection is the address of a collection of posts between servers
// (roadmap row 66), and CollectionCreate that of its making.
func (a Addresses) Collection(uuid string) string       { return a.Site.CollectionID(uuid) }
func (a Addresses) CollectionCreate(uuid string) string { return a.Collection(uuid) + "/activity" }

// An event made here, and the activity that made it (roadmap row 200).
func (a Addresses) Event(uuid string) string       { return a.Site.EventID(uuid) }
func (a Addresses) EventCreate(uuid string) string { return a.Event(uuid) + "/activity" }

// EventUUIDOf is the uuid of an event here from its address, or "" when
// the address is not one.
func (a Addresses) EventUUIDOf(address string) string {
	rest, ok := strings.CutPrefix(address, a.Site.EventID(""))
	if !ok || rest == "" || strings.ContainsAny(rest, "/?#") {
		return ""
	}
	return rest
}

// CollectionAnnouncement is the address of the post that tells timelines
// of a collection (decision 55), and CollectionAnnouncementCreate that of
// its being posted.
func (a Addresses) CollectionAnnouncement(uuid string) string {
	return a.Collection(uuid) + "/announcement"
}
func (a Addresses) CollectionAnnouncementCreate(uuid string) string {
	return a.CollectionAnnouncement(uuid) + "/activity"
}

// QuoteRequest is the address of a note's asking to quote a post on
// another server (roadmap row 156): one for each note, as it asks once.
func (a Addresses) QuoteRequest(uuid string) string { return a.Note(uuid) + "/quote" }

// QuoteStamp is the address of a stamp given here (FEP-044f): for a quote
// of one post here by another, the quoting note's UUID; for a post
// elsewhere that quotes one here, the stamp's own.
func (a Addresses) QuoteStamp(uuid string) string { return a.Site.API("/ap/quotes/" + uuid) }

// LocationPage is where a location is read, in the web app.
func (a Addresses) LocationPage(id int64, alias string) string {
	return a.Site.Web(fmt.Sprintf("/locations/%d-%s/", id, alias))
}

// PostPage is where a post is read, in the web app, by its kind:
// /notes/12, /photos/12 (anahita-libs/posts).
func (a Addresses) PostPage(post *entities.AnahitaNode) string {
	return a.Site.Web(posts.Page(post.Type, post.ID))
}

// Video and VideoPoster are a video post's file and the still shown before
// it plays, as other servers fetch them, by the post's UUID.
func (a Addresses) Video(uuid string) string {
	return a.Site.API(fmt.Sprintf("/ap/notes/%s/video", uuid))
}

// Recording is one of an audio album's recordings after its first, as
// other servers fetch it: by the post's UUID and its place, from 0
// (roadmap row 205 of anahita-web). The first is Video's.
func (a Addresses) Recording(uuid string, position int) string {
	return a.Site.API(fmt.Sprintf("/ap/notes/%s/recordings/%d", uuid, position))
}

func (a Addresses) VideoPoster(uuid string) string {
	return a.Site.API(fmt.Sprintf("/ap/notes/%s/poster", uuid))
}

// Picture is one of a photo post's pictures, as other servers fetch it:
// by the post's UUID and where the picture comes in it, from 0.
func (a Addresses) Picture(uuid string, position int) string {
	return a.Site.API(fmt.Sprintf("/ap/notes/%s/pictures/%d", uuid, position))
}

// A message sent from here, and a chat, by the address other servers know
// them by (anahita-web roadmap row 123, phase 2). Neither is served:
// nobody fetches a message.
func (a Addresses) Message(uuid string) string { return a.Site.API("/ap/messages/" + uuid) }
func (a Addresses) Chat(uuid string) string    { return a.Site.API("/ap/chats/" + uuid) }

// MessagePhoto is a photo of a message sent from here, by its token: the
// only address of it, and the only gate (anahita-web roadmap row 250).
func (a Addresses) MessagePhoto(token string) string {
	return a.Site.API("/ap/message-photos/" + token)
}

// MessageVoiceNote is the voice note of a message sent from here, by its
// token, as MessagePhoto is a photo (anahita-web roadmap row 256).
func (a Addresses) MessageVoiceNote(token string) string {
	return a.Site.API("/ap/message-voice-notes/" + token)
}

// Key is the name of a person's signing key: their address, and which key.
func (a Addresses) Key(uuid string) string { return a.Actor(uuid) + "#main-key" }

// Instance is the installation's own address, for what it signs as itself.
func (a Addresses) Instance() string    { return a.Site.API("/ap/actor") }
func (a Addresses) InstanceKey() string { return a.Instance() + "#main-key" }

// SharedInbox takes what is for anybody here, sent once and not once for
// each of them.
func (a Addresses) SharedInbox() string { return a.Site.API("/inbox") }

// Profile is where a person is looked at, in the web app: at their alias,
// /@ana, as they are known here (@ana@example.org).
func (a Addresses) Profile(alias string) string { return a.Site.Web("/@" + alias) }

// AliasOf is whose profile in the web app an address is, or "" for any
// other address: /@ana, or the older /people/ana, which still leads there.
func (a Addresses) AliasOf(address string) string {
	for _, prefix := range []string{a.Site.Web("/@"), a.Site.Web("/people/")} {
		rest, ok := strings.CutPrefix(strings.TrimSuffix(address, "/"), prefix)
		if !ok {
			continue
		}
		if rest == "" || strings.ContainsAny(rest, "/?#@ ") {
			return ""
		}
		return rest
	}
	return ""
}

// Hashtag is a hashtag's page in the web app, by the address it is given
// to other servers: /tags/<name>, which leads to /hashtags/<name> there.
//
// Not the web app's own address for it, because of who reads this one.
// Mastodon, and most of what speaks to it, has a hashtag's page at
// /tags/<name>, and some of the apps people read with take a link for a
// hashtag's by that shape: a link to /hashtags/<name> was opened in a
// browser by Mastodon's own phone app, where one to /tags/<name> opens the
// hashtag in the app.
func (a Addresses) Hashtag(tag string) string { return a.Site.Web("/tags/" + tag) }

// Avatar and Cover are a profile's pictures, at an address that names
// which picture it is: the stored file's name, new with each upload. Mastodon
// downloads a picture again only when its address changes, so at one address
// that stayed, a new profile photo never reached anybody's server (roadmap
// row 163). The address answers whatever follows `?v=`, with the picture the
// profile has now.
func (a Addresses) Avatar(uuid, filename string) string {
	return versioned(a.Site.API("/avatars/"+uuid+"/large"), filename)
}
func (a Addresses) Cover(uuid, filename string) string {
	return versioned(a.Site.API("/covers/"+uuid+"/large"), filename)
}

func versioned(address, filename string) string {
	if filename == "" {
		return address
	}
	return address + "?v=" + url.QueryEscape(filename)
}

// NoteUUIDOf is the UUID in the address of one of our own notes, or "" for
// any other address.
func (a Addresses) NoteUUIDOf(address string) string {
	rest, ok := strings.CutPrefix(address, a.Site.API("/ap/notes/"))
	if !ok || rest == "" || strings.ContainsAny(rest, "/?#") {
		return ""
	}
	return rest
}

// CollectionUUIDOf is the UUID in the address of one of our own
// collections, or "" for any other address.
func (a Addresses) CollectionUUIDOf(address string) string {
	rest, ok := strings.CutPrefix(address, a.Site.API("/ap/collections/"))
	if !ok || rest == "" || strings.ContainsAny(rest, "/?#") {
		return ""
	}
	return rest
}

// CollectionAnsweredUUIDOf is the UUID of one of our own collections when
// an address is the collection's or its announcement's: what a reply from
// another server answers when it answers a collection (decision 55). ""
// for any other address.
func (a Addresses) CollectionAnsweredUUIDOf(address string) string {
	if uuid := a.CollectionUUIDOf(strings.TrimSuffix(address, "/announcement")); uuid != "" {
		return uuid
	}
	return ""
}

// UUIDOf is the UUID in one of our own actors' addresses, or "" for any
// other address.
func (a Addresses) UUIDOf(address string) string {
	rest, ok := strings.CutPrefix(address, a.Site.API("/ap/users/"))
	if !ok || rest == "" || strings.ContainsAny(rest, "/?#") {
		return ""
	}
	return rest
}
