package main

import (
	"encoding/json"
	"net/http"

	"activitypub/ap"
	"activitypub/cmd/api/handlers"

	"anahita-libs/apidoc"
)

// --- What other servers ask ---
// Finding somebody here, sending activities here, and reading what went
// out. Public: no token is needed, since a server has none, and who is
// answered for is decided in each handler: it is only ever somebody who
// chose to be on the fediverse. r.setViewer is on each all the same,
// because it is what answers for a site that is for members only.
func (r *Routes) serverRoutes(api *apidoc.Router) {
	// The media type of what is sent and taken in ActivityStreams.
	activity := "application/activity+json"

	// The opening of the description of each route that answers in
	// ActivityStreams.
	server := "For other servers, in ActivityStreams " +
		"(https://www.w3.org/TR/activitystreams-vocabulary/). "

	// The refusal of somebody who is not here, or not on the fediverse.
	gone := "nobody here by that name is on the fediverse"

	api.GET("/.well-known/webfinger", r.handler.WebFinger, r.setViewer).
		Summary("Who an account is").
		Describe("WebFinger (RFC 7033): where another server finds somebody here by their handle.").
		Viewer(apidoc.Anyone).
		Media("application/jrd+json").
		Takes(&handlers.WebFingerRequest{}).
		Unbound().
		Sends(http.StatusOK, ap.JRD{}).
		Refuses(http.StatusBadRequest, "no resource, or not one that is asked about").
		Refuses(http.StatusNotFound, gone)

	api.GET("/.well-known/host-meta", r.handler.HostMeta, r.setViewer).
		Summary("Where WebFinger is").
		Describe("An XRD document (RFC 6415), for servers that look for WebFinger this way.").
		Viewer(apidoc.Anyone).
		Media("application/xrd+xml").
		Sends(http.StatusOK, "", "the XRD document")

	// --- Inboxes ---
	// Where other servers send what somebody did: one for the whole
	// installation, and one for each person. They are the same door, so
	// inbox describes both.
	inbox := func(route *apidoc.Route) {
		route.
			Summary("Take an activity from another server").
			Describe(server+"Signed with HTTP Signatures; what is not signed by whoever is said "+
				"to have done it is not believed. Six hundred a minute from one address. Taken, "+
				"whether or not anything is done with it.").
			Viewer(apidoc.Anyone).
			Media(activity).
			TakesBody(json.RawMessage{}).
			SendsNothing(http.StatusAccepted, "taken").
			Refuses(http.StatusUnauthorized, "not signed, or the signature does not check, or not "+
				"by whoever is said to have done it").
			Refuses(http.StatusForbidden, "the server it came from is refused").
			Refuses(http.StatusNotFound, gone).
			Refuses(http.StatusRequestEntityTooLarge, "too large").
			Refuses(http.StatusTooManyRequests, "too many from one address").
			Refuses(http.StatusServiceUnavailable, "it could not be kept now; send it again")
	}
	api.POST("/inbox", r.handler.Inbox, r.setViewer).With(inbox)

	// --- Profiles and posts, as other servers read them ---
	// Under /ap, as each actor's and each post's address says. A browser
	// asking for a profile or a post is sent to the web app instead.
	ap_ := api.Group("ap")

	ap_.POST("/users/:uuid/inbox", r.handler.Inbox, r.setViewer).
		With(inbox).
		Takes(&handlers.ActorRef{}).
		Unbound()

	ap_.GET("/actor", r.handler.InstanceActor, r.setViewer).
		Summary("The installation itself").
		Describe(server+"The actor that signs what the installation asks of other servers.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Sends(http.StatusOK, ap.Actor{}).
		Refuses(http.StatusNotFound, "the installation is not on the fediverse").
		Refuses(http.StatusServiceUnavailable, "its key cannot be read now")

	ap_.GET("/users/:uuid", r.handler.Actor, r.setViewer).
		Summary("Somebody here, as other servers see them").
		Describe(server+"A `Person`, or an `Organization` for a Channel, with their public key.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.ActorRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Actor{}).
		SendsNothing(http.StatusFound, "a browser, asking for text/html, is sent to their profile "+
			"in the web app, the actor's `url`").
		Refuses(http.StatusNotFound, gone).
		Refuses(http.StatusServiceUnavailable, "their key cannot be read now")

	ap_.GET("/users/:uuid/followers", r.handler.Followers, r.setViewer).
		Summary("How many follow them").
		Describe(server+"A collection with its count and no items.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.ActorRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Collection{}).
		Refuses(http.StatusNotFound, gone)

	ap_.GET("/users/:uuid/moderators", r.handler.Moderators, r.setViewer).
		Summary("Who moderates a group").
		Describe(server+"A group's admins who are on the fediverse, by their addresses (roadmap row 73): "+
			"its `moderators` and `attributedTo`, as Pixelfed and Lemmy read them. Nobody who is not "+
			"on the fediverse is named.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.ActorRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Members{}).
		Refuses(http.StatusNotFound, "no group here on the fediverse at that address")

	ap_.GET("/users/:uuid/following", r.handler.Following, r.setViewer).
		Summary("How many they follow").
		Describe(server+"A collection with its count and no items.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.ActorRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Collection{}).
		Refuses(http.StatusNotFound, gone)

	ap_.GET("/users/:uuid/outbox", r.handler.Outbox, r.setViewer).
		Summary("How many posts they have sent out").
		Describe(server+"A collection with its count and no items.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.ActorRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Collection{}).
		Refuses(http.StatusNotFound, gone).
		Refuses(http.StatusServiceUnavailable, "it cannot be counted now")

	ap_.GET("/notes/:uuid", r.handler.Note, r.setViewer).
		Summary("A post, as other servers see it").
		Describe(server+"A `Note`, of somebody on the fediverse, open to everybody.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.NoteRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Note{}).
		SendsNothing(http.StatusFound, "a browser, asking for text/html, is sent to the post's "+
			"page in the web app, the note's `url`").
		Refuses(http.StatusNotFound, "there is no such post that went out")

	ap_.GET("/notes/:uuid/likes", r.handler.NoteLikes, r.setViewer).
		Summary("How many like a post").
		Describe(server+"A `Collection` with only its `totalItems`: how many like a post that went "+
			"out, and never who. The post carries it as its `likes`.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.NoteRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Collection{}).
		Refuses(http.StatusNotFound, "there is no such post that went out")

	ap_.GET("/notes/:uuid/shares", r.handler.NoteShares, r.setViewer).
		Summary("How many reposted a post").
		Describe(server+"A `Collection` with only its `totalItems`: how many have reposted a post "+
			"that went out, and never who. The post carries it as its `shares`.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.NoteRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Collection{}).
		Refuses(http.StatusNotFound, "there is no such post that went out")

	ap_.GET("/collections/:uuid", r.handler.Collection, r.setViewer).
		Summary("A collection of posts, as other servers see it").
		Describe(server+"An `OrderedCollection` of the addresses of the posts in it, in order, of "+
			"the ones other servers have and a visitor could see (roadmap row 66).").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.NoteRef{}).
		Unbound().
		Sends(http.StatusOK, ap.PostCollection{}).
		SendsNothing(http.StatusFound, "a browser, asking for text/html, is sent to the collection's "+
			"page in the web app, its `url`").
		Refuses(http.StatusNotFound, "there is no such collection that went out")

	ap_.GET("/events/:uuid", r.handler.Event, r.setViewer).
		Summary("An event, as other servers see it").
		Describe(server+"An `Event` made here, sent by its host, the group or the channel that "+
			"hosts it or else the person who made it, while anybody may see it and the host is on the "+
			"fediverse (roadmap row 200): its name, a first line saying when, then its description; "+
			"`startTime`, `endTime`, its zone as `timezone`, `eventStatus`, a public venue tagged on it "+
			"as `location`, its cover and its page. Never who is going, where it is held, or where to "+
			"join it online.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.NoteRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Event{}).
		SendsNothing(http.StatusFound, "a browser, asking for text/html, is sent to the event's "+
			"page in the web app, its `url`").
		Refuses(http.StatusNotFound, "there is no such event that goes out")

	ap_.GET("/collections/:uuid/announcement", r.handler.CollectionAnnouncement, r.setViewer).
		Summary("The post that told timelines of a collection").
		Describe(server+"A `Note` of a collection's title, description, cover and page, sent once "+
			"when it was first published and public, for servers that show no `OrderedCollection`; "+
			"its `tag` names the collection as an object link (FEP-e232; roadmap row 66, decision 55).").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.NoteRef{}).
		Unbound().
		Sends(http.StatusOK, ap.Note{}).
		SendsNothing(http.StatusFound, "a browser, asking for text/html, is sent to the collection's "+
			"page in the web app").
		Refuses(http.StatusNotFound, "there is no such collection that went out")

	// A stamp: a quote of a post here approved (roadmap row 156, FEP-044f).
	ap_.GET("/quotes/:uuid", r.handler.QuoteStamp, r.setViewer).
		Summary("A quote's stamp").
		Describe(server+"A `QuoteAuthorization`: the author of a post here let another post quote "+
			"it. Given to a post on another server that asked with a `QuoteRequest`, or made for "+
			"a post here that quotes another here, and there only while the quote is.").
		Viewer(apidoc.Anyone).
		Media(activity).
		Takes(&handlers.NoteRef{}).
		Unbound().
		Sends(http.StatusOK, ap.QuoteAuthorization{}).
		Refuses(http.StatusNotFound, "there is no such stamp, or the quote it approved is gone")

	// A post's files, each a redirect to storage, for a server that was
	// sent the post: a photo post's pictures, a video post's video and its
	// poster.
	ap_.GET("/notes/:uuid/pictures/:position", r.handler.Picture, r.setViewer).
		Summary("A picture of a post").
		Describe("For a server that was sent the post: a redirect to the picture in storage.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.NotePictureRef{}).
		Unbound().
		SendsNothing(http.StatusFound, "the picture is at the address in Location").
		Refuses(http.StatusNotFound, "there is no such picture of a post that went out")

	// A photo of a message, for a server the message went to (anahita-web
	// roadmap row 250).
	ap_.GET("/message-photos/:token", r.handler.MessagePhoto, r.setViewer).
		Summary("A photo of a message").
		Describe("For a server a message went to: the photo, at its largest size, while the "+
			"message is there. The token in the address is the only gate, for servers fetch "+
			"pictures without signing; it is sent only to the people of its chat. Not kept by "+
			"caches between.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.MessagePhotoRef{}).
		Unbound().
		Media("image/jpeg").
		Sends(http.StatusOK, []byte{}, "the photo: a JPEG, or a PNG with something see-through").
		Refuses(http.StatusNotFound, "there is no such photo, or its message is gone")

	// The voice note of a message, for a server the message went to
	// (anahita-web roadmap row 256).
	ap_.GET("/message-voice-notes/:token", r.handler.MessageVoiceNote, r.setViewer).
		Summary("A voice note of a message").
		Describe("For a server a message went to: the voice note, an M4A, while the message is "+
			"there. The token in the address is the only gate, as for a message's photos; it is "+
			"sent only to the people of its chat. Not kept by caches between.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.MessageVoiceNoteRef{}).
		Unbound().
		Media("audio/mp4").
		Sends(http.StatusOK, []byte{}, "the voice note: AAC in an M4A").
		Refuses(http.StatusNotFound, "there is no such voice note, or its message is gone")

	ap_.GET("/notes/:uuid/video", r.handler.Video, r.setViewer).
		Summary("The video of a post").
		Describe("For a server that was sent the post: a redirect to the file in storage.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.NoteRef{}).
		Unbound().
		SendsNothing(http.StatusFound, "the file is at the address in Location").
		Refuses(http.StatusNotFound, "there is no such video of a post that went out")

	ap_.GET("/notes/:uuid/captions/:file", r.handler.Captions, r.setViewer).
		Summary("A video's captions").
		Describe("For a server that was sent the post: a redirect to one of its WebVTT tracks in "+
			"storage, as `subtitleLanguage` names it, `<n>.vtt` (roadmap row 231 of anahita-web).").
		Viewer(apidoc.Anyone).
		Takes(&handlers.NoteCaptionsRef{}).
		Unbound().
		SendsNothing(http.StatusFound, "the file is at the address in Location").
		Refuses(http.StatusNotFound, "there is no such track of a post that went out")

	ap_.GET("/notes/:uuid/recordings/:position", r.handler.Recording, r.setViewer).
		Summary("One recording of an audio album").
		Describe("For a server that was sent the post: a redirect to the file in storage. "+
			"Its place, from 0 (roadmap row 205 of anahita-web).").
		Viewer(apidoc.Anyone).
		Takes(&handlers.NoteRecordingRef{}).
		Unbound().
		SendsNothing(http.StatusFound, "the file is at the address in Location").
		Refuses(http.StatusNotFound, "there is no such recording of a post that went out")

	ap_.GET("/notes/:uuid/poster", r.handler.VideoPoster, r.setViewer).
		Summary("The poster of a video post").
		Describe("For a server that was sent the post: a redirect to the picture in storage.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.NoteRef{}).
		Unbound().
		SendsNothing(http.StatusFound, "the picture is at the address in Location").
		Refuses(http.StatusNotFound, "there is no such video of a post that went out")
}
