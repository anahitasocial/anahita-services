package main

import (
	"net/http"

	"message/cmd/api/handlers"

	"anahita-libs/apidoc"
	libs_constants "anahita-libs/constants"
	"anahita-libs/middleware"
	"anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

type Routes struct {
	handler   *handlers.Handlers
	authorize echo.MiddlewareFunc
}

func NewRoutes(handler *handlers.Handlers, authorize echo.MiddlewareFunc) *Routes {
	return &Routes{handler: handler, authorize: authorize}
}

// Init registers the routes, each with its description, and answers with
// the descriptions: docs/api/message-service.json is made of them.
func (r *Routes) Init(e *echo.Echo) *apidoc.Service {
	doc := apidoc.NewService("message-service", "Messages",
		"Direct messages between people here, with people on other ActivityPub servers as "+
			"private mentions, and with people on Bluesky through each person's own connected account: "+
			"chats of two, or of up to 10 with admins and "+
			"an invite link, each message kept encrypted under its chat's own key (messages.md). "+
			"Who may write to somebody is their choice; anybody else's message waits as a request.").
		Federates(apidoc.Fediverse, apidoc.Bluesky)
	api := doc.On(e)

	// Every route needs a token, and the token the scope it names: no app
	// given anything else reads or sends messages (docs/oauth.md).
	read := libs_constants.OAuthScopeMessagesRead
	write := libs_constants.OAuthScopeMessagesWrite
	canRead := middleware.RequireScope(read)
	canWrite := middleware.RequireScope(write)

	h := r.handler
	g := api.Group("messages", r.authorize)

	// --- Chats ---

	g.GET("/chats", h.Chat.Browse, canRead).
		Summary("The viewer's chats").
		Describe("Newest message first, each with the others in it and its newest message. "+
			"`state=request` lists the requests waiting for the viewer instead; `with=` a person's "+
			"id, the viewer's chat of two with them alone, if there is one they have not left.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.ChatsBrowseRequest{}).
		Sends(http.StatusOK, responses.List[*handlers.ChatResponse]{})

	g.POST("/chats", h.Chat.Add, canWrite).
		Summary("Write to people").
		Describe("Begins a chat with one to nine people here, with its first message; the viewer "+
			"is its first admin. With one person it is a chat of two, and when there is one "+
			"between them already, writes in it (200); with more it may have a `name`. Each is in "+
			"it or asked, by their own choice of who may message them: people they follow (the "+
			"default), and their followers, anyone, or nobody. A block either way, or somebody "+
			"who takes no messages, refuses the whole. Somebody on Bluesky is written to alone, "+
			"as the viewer's own Bluesky account, if Bluesky lets it: in their chat there, kept "+
			"here once its first message is there. 20 new chats an hour.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ChatAddRequest{}).
		Sends(http.StatusCreated, handlers.ChatResponse{}).
		Sends(http.StatusOK, handlers.ChatResponse{}, "written in the chat there is").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			handlers.RefusedPeople, handlers.RefusedLength, handlers.RefusedPost, handlers.RefusedName,
			handlers.RefusedBlueskyAlone, handlers.RefusedPhotos).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBlueskyAccount).
		Sends(http.StatusBadGateway, responses.Refusal{}, handlers.RefusedNotSent).
		Sends(http.StatusForbidden, responses.Refusal{}, handlers.RefusedCannotMessage).
		Refuses(http.StatusTooManyRequests, "the viewer began 20 chats in the last hour")

	g.GET("/chats/:id", h.Chat.Read, canRead).
		Summary("One chat").
		Describe("Without its messages, which are read with `GET /messages/chats/{id}/messages`.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.ChatRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Refuses(http.StatusNotFound, "the viewer is not in it, or declined or left it")

	g.PATCH("/chats/:id", h.Chat.Edit, canWrite).
		Summary("Name a chat").
		Describe("An admin's: `name`, up to 100 characters, or \"\" for none. A chat of two has none.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.ChatEditRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedName, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.PUT("/chats/:id/vanish", h.Chat.VanishEdit, canWrite).
		Summary("Set a chat's timer for vanishing messages").
		Describe("Either of two in a chat of two, an admin in a larger one: `after`, in seconds, 0 (off), "+
			"86400 (a day), 604800 (a week) or 2419200 (four weeks). A message sent while it is set vanishes "+
			"that long after, for everybody: shown to nobody from then, and deleted within minutes, on the "+
			"fediverse too when it was written here. What was sent before keeps the time it had. "+
			"A change says so in the chat, as the notice `vanish`. Never in a chat on Bluesky.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.VanishEditRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedVanish).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins, in a chat of more than two").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/chats/:id/avatar", h.Chat.AvatarAdd, canWrite).
		Summary("Give a chat a photo").
		Describe("An admin's, in a chat of three or more, in place of any it had: a picture "+
			"in the form's `avatar` field, up to 10 MB and 50 million pixels, stored in the sizes "+
			"a profile photo is. Seen by its followers alone, at addresses that last a short while.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.ChatRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Sends(http.StatusBadRequest, responses.Refusal{}, handlers.RefusedFileRequired, handlers.RefusedFileUnreadable).
		Sends(http.StatusUnsupportedMediaType, responses.Refusal{}, handlers.RefusedFileUnsupported).
		Sends(http.StatusRequestEntityTooLarge, responses.Refusal{}, handlers.RefusedFileTooLarge).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.DELETE("/chats/:id/avatar", h.Chat.AvatarDelete, canWrite).
		Summary("Take a chat's photo away").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.ChatRequest{}).
		SendsNothing(http.StatusNoContent, "taken away, or there was none").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/chats/:id/followers", h.Chat.FollowersAdd, canWrite).
		Summary("Add people to a chat").
		Describe("An admin's. People here, each in it or asked by their own choice of who may "+
			"message them, as when a chat begins; and those asking to join by its invite link, "+
			"who are in it from now. Those in it or asked already are left as they are. A chat "+
			"has at most 10 people; one of two has nobody added: begin a new chat instead. Counted "+
			"with the chats begun, 20 an hour. Somebody added reads only what is written after "+
			"they join; what came before stays the others' alone.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.FollowersAddRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			handlers.RefusedPeople, handlers.RefusedFull, handlers.RefusedDirect, handlers.RefusedBlueskyAlone).
		Sends(http.StatusForbidden, responses.Refusal{}, handlers.RefusedCannotMessage).
		Refuses(http.StatusNotFound, "the viewer is not in it").
		Refuses(http.StatusTooManyRequests, "the viewer began or added to 20 chats in the last hour")

	g.DELETE("/chats/:id/followers/:person_id", h.Chat.FollowerRemove, canWrite).
		Summary("Take somebody out of a chat").
		Describe("An admin's, for anybody in it, asked, or asking to join; one leaves oneself "+
			"instead. Nothing more of it reaches them, and they are not told.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.FollowerRequest{}).
		SendsNothing(http.StatusNoContent, "taken out").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusConflict, "it is the viewer, who leaves instead").
		Refuses(http.StatusNotFound, "the viewer is not in it, or the person is not")

	g.PUT("/chats/:id/followers/:person_id/role", h.Chat.FollowerRole, canWrite).
		Summary("Make somebody an admin, or a follower again").
		Describe("An admin's, for somebody in it. A chat keeps at least one admin.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.RoleRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusConflict, "it would leave the chat with no admin").
		Refuses(http.StatusNotFound, "the viewer is not in it, or the person is not")

	g.POST("/chats/:id/invite", h.Chat.InviteAdd, canWrite).
		Summary("Make a chat's invite link").
		Describe("An admin's, in place of the link it had, which stops working. Whoever opens "+
			"it asks to join, and an admin accepts them, or not. Its admins see the code with "+
			"the chat.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.ChatRequest{}).
		Sends(http.StatusCreated, handlers.InviteResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.DELETE("/chats/:id/invite", h.Chat.InviteDelete, canWrite).
		Summary("End a chat's invite link").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.ChatRequest{}).
		SendsNothing(http.StatusNoContent, "ended").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.GET("/invites/:code", h.Chat.InviteRead, canRead).
		Summary("What an invite link shows").
		Describe("The chat's name, if any, and how many are in it, never who; and where the "+
			"viewer stands. Its id only once they are in it.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.InviteRequest{}).
		Sends(http.StatusOK, handlers.InviteResponse{}).
		Refuses(http.StatusNotFound, "no chat has this link")

	g.POST("/invites/:code/join", h.Chat.InviteJoin, canWrite).
		Summary("Ask to join a chat").
		Describe("By its invite link: the viewer asks, and an admin accepts them, or not; they "+
			"read nothing of it until then. Somebody asked to be in it already is in it from now. "+
			"Counted with the chats begun, 20 an hour.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.InviteRequest{}).
		Sends(http.StatusOK, handlers.InviteResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedFull).
		Refuses(http.StatusNotFound, "no chat has this link").
		Refuses(http.StatusTooManyRequests, "the viewer began or asked to join 20 chats in the last hour")

	g.POST("/chats/:id/group", h.Chat.GroupAsk, canWrite).
		Summary("Ask to make a chat a group").
		Describe("An admin's, in a chat of three or more: `keep`, whether its messages are kept, "+
			"as a topic in the group its followers alone see, with no replies, or deleted. Everybody "+
			"is told in the chat; for a day any follower may stop it, and anybody may take their "+
			"own messages out of what is kept. Then its admins may go on, for seven days, after "+
			"which it lapses.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.GroupAskRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusConflict, "it is asked already").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.DELETE("/chats/:id/group", h.Chat.GroupStop, canWrite).
		Summary("Stop a chat becoming a group").
		Describe("Any follower's through the day after it was asked; its admins' after that. "+
			"Everybody is told in the chat.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ChatRequest{}).
		SendsNothing(http.StatusNoContent, "stopped").
		Refuses(http.StatusForbidden, "the day has passed and the viewer is not one of its admins, or they are only asked").
		Refuses(http.StatusConflict, "nobody asked").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.PUT("/chats/:id/group/kept-out", h.Chat.GroupKeepOut, canWrite).
		Summary("Take one's own messages out of what is kept").
		Describe("`out`, true to take them out, false to put them back, while a chat whose "+
			"messages are kept is becoming a group.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.KeepOutRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Refuses(http.StatusForbidden, "the viewer is only asked").
		Refuses(http.StatusConflict, "nobody asked, or its messages are not kept").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.PUT("/chats/:id/group", h.Chat.GroupMove, canWrite).
		Summary("Move a chat into its group").
		Describe("The last step, for an admin once the day has passed: `group_id` is the group "+
			"they made for it, through POST /groups with `from_chat`. Its messages, if kept, become "+
			"a topic in the group and its replies, oldest first, each its own author's, without "+
			"anybody's who took theirs out; its admins become the group's admins and its followers "+
			"follow the group, and the chat is deleted. If the messages cannot be kept, nothing is done.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.GroupMoveRequest{}).
		Sends(http.StatusOK, handlers.GroupMovedResponse{}).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusConflict, "it is not ready to become a group, or the group was not made for it: `group_unsuited`").
		Refuses(http.StatusNotFound, "the viewer is not in it, or there is no such group")

	g.POST("/chats/:id/accept", h.Chat.Accept, canWrite).
		Summary("Accept a request").
		Describe("The viewer is in the chat from now, and is told of each message.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ChatRequest{}).
		SendsNothing(http.StatusNoContent, "accepted").
		Refuses(http.StatusConflict, "it is not a request").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/chats/:id/decline", h.Chat.Decline, canWrite).
		Summary("Decline a request").
		Describe("Gone from the viewer's list, and nothing more of it reaches them. Whoever wrote "+
			"is not told.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ChatRequest{}).
		SendsNothing(http.StatusNoContent, "declined").
		Refuses(http.StatusConflict, "it is not a request").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/chats/:id/leave", h.Chat.Leave, canWrite).
		Summary("Leave a chat").
		Describe("Nothing more of it reaches the viewer. When the last admin leaves, the "+
			"follower there longest becomes one. Once nobody is in it, it is deleted, with its "+
			"key, so that its messages can never be read again, nor from a backup taken after. A chat of two is "+
			"only taken off the viewer's list: it can still be read, and writing in it brings it "+
			"back, for there is only ever one between two people.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ChatRequest{}).
		SendsNothing(http.StatusNoContent, "left").
		Refuses(http.StatusConflict, "the viewer has not accepted it").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/chats/read", h.Chat.MarkAllRead, canWrite).
		Summary("Mark all as read").
		Describe("Every chat the viewer accepted, as far as its newest message; requests stay "+
			"as they are. The viewer's alone: nobody else is told. In a chat on Bluesky, "+
			"Bluesky is told too.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		SendsNothing(http.StatusNoContent, "marked")

	g.POST("/chats/:id/read", h.Chat.MarkRead, canWrite).
		Summary("Mark as read").
		Describe("As far as a message. The viewer's alone: nobody else is told.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ReadRequest{}).
		SendsNothing(http.StatusNoContent, "marked").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.GET("/unread", h.Chat.Unread, canRead).
		Summary("What waits").
		Describe("How many chats have a message the viewer has not read, how many requests "+
			"wait for them, and how many people ask to join the chats they are an admin of.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Sends(http.StatusOK, handlers.UnreadResponse{})

	// --- Messages ---

	g.GET("/chats/:id/messages", h.Message.Browse, canRead).
		Summary("A chat's messages").
		Describe("Newest first, but those of anybody the viewer blocks; `before` a message's id "+
			"for the page before it.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.MessagesBrowseRequest{}).
		Sends(http.StatusOK, handlers.MessagesResponse{}).
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/chats/:id/messages", h.Message.Add, canWrite).
		Summary("Write in a chat").
		Describe("Words, up to 1,000 characters, a post shared, up to four photos added to the chat "+
			"first (`photos`, each with a `description`), or some of each; or a voice note added "+
			"first (`voice_note`), alone; `reply_to` quotes a "+
			"message of the chat above it. Answering a request accepts it. In a chat of two, a "+
			"block either way refuses it. In a chat of several, `@alias` of somebody in it tells "+
			"them, never the words. In a chat on Bluesky it goes there at once, as the viewer's "+
			"own Bluesky account, and is kept only once it is there. 30 a minute.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBlueskyAccount).
		Sends(http.StatusBadGateway, responses.Refusal{}, handlers.RefusedNotSent).
		Takes(&handlers.MessageAddRequest{}).
		Sends(http.StatusCreated, handlers.MessageResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedLength, handlers.RefusedPost, handlers.RefusedReply, handlers.RefusedPhotos, handlers.RefusedVoiceNote).
		Sends(http.StatusForbidden, responses.Refusal{}, handlers.RefusedCannotMessage).
		Refuses(http.StatusNotFound, "the viewer is not in it").
		Refuses(http.StatusTooManyRequests, "the viewer wrote 30 messages in the last minute")

	// --- Photos in messages ---

	g.POST("/chats/:id/photos", h.Photo.Add, canWrite).
		Summary("Add a photo, to send").
		Describe("A picture in the form's `photo` field, up to 10 MB and 50 million pixels, for a "+
			"message the viewer is about to send in the chat: made in the sizes a post's photo is, "+
			"each kept encrypted under the chat's key, and named in the message's `photos`. Seen by "+
			"its sender alone until then; removed after a day if never sent. Not in a chat on "+
			"Bluesky, which takes none. 30 a minute.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.PhotoAddRequest{}).
		Sends(http.StatusCreated, handlers.PhotoResponse{}).
		Sends(http.StatusBadRequest, responses.Refusal{}, handlers.RefusedFileRequired, handlers.RefusedFileUnreadable).
		Sends(http.StatusUnsupportedMediaType, responses.Refusal{}, handlers.RefusedFileUnsupported).
		Sends(http.StatusRequestEntityTooLarge, responses.Refusal{}, handlers.RefusedFileTooLarge).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedPhotos).
		Refuses(http.StatusNotFound, "the viewer is not in it").
		Refuses(http.StatusTooManyRequests, "the viewer added 30 photos in the last minute")

	g.GET("/chats/:id/photos/:photo_id/:size", h.Photo.Read, canRead).
		Summary("A photo in a message").
		Describe("One size of it, opened for somebody who may read its message: in the chat since "+
			"before it was sent, as the messages are, not removed by them, and not by somebody "+
			"they block; or not yet sent, for whoever added it. Kept by the browser for a day, "+
			"for the viewer alone.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.PhotoReadRequest{}).
		Media("image/jpeg").
		Sends(http.StatusOK, []byte{}, "the photo: a JPEG, or a PNG with something see-through").
		SendsNothing(http.StatusNotModified, "the browser has it already").
		Refuses(http.StatusNotFound, "there is no such photo the viewer may see")

	// --- Voice notes in messages ---

	g.POST("/chats/:id/voice-notes", h.VoiceNote.Add, canWrite).
		Summary("Add a voice note, to send").
		Describe("A recording in the form's `voice_note` field, up to 10 MB and five minutes, as a "+
			"browser records it (WebM with Opus, or MP4 with AAC) or in any common sound format, for a "+
			"message the viewer is about to send in the chat: made into one M4A, mono, with its "+
			"waveform, kept encrypted under the chat's key, and named in the message's `voice_note`. "+
			"Heard by its sender alone until then; removed after a day if never sent. Not in a chat on "+
			"Bluesky, which takes none. 10 a minute.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.VoiceNoteAddRequest{}).
		Sends(http.StatusCreated, handlers.VoiceNoteResponse{}).
		Sends(http.StatusBadRequest, responses.Refusal{}, handlers.RefusedFileRequired, handlers.RefusedVoiceNoteUnreadable).
		Sends(http.StatusRequestEntityTooLarge, responses.Refusal{}, handlers.RefusedFileTooLarge).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedVoiceNoteUnreadable, handlers.RefusedVoiceNoteTooLong).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedVoiceNote).
		Refuses(http.StatusNotFound, "the viewer is not in it").
		Refuses(http.StatusTooManyRequests, "the viewer added 10 voice notes in the last minute")

	g.GET("/chats/:id/voice-notes/:voice_note_id", h.VoiceNote.Read, canRead).
		Summary("A voice note in a message").
		Describe("The M4A, opened for somebody who may read its message, as a photo is; a part of it "+
			"when asked with Range, as a browser asks before it plays. Kept by the browser for a day, "+
			"for the viewer alone.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.VoiceNoteReadRequest{}).
		Media("audio/mp4").
		Sends(http.StatusOK, []byte{}, "the voice note: AAC in an M4A").
		Sends(http.StatusPartialContent, []byte{}, "the part asked for").
		SendsNothing(http.StatusNotModified, "the browser has it already").
		Refuses(http.StatusNotFound, "there is no such voice note the viewer may hear")

	g.DELETE("/chats/:id/messages/:message_id", h.Message.Delete, canWrite).
		Summary("Delete a message").
		Describe("One of the viewer's own, for everybody.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Sends(http.StatusConflict, responses.Refusal{}, handlers.RefusedBluesky).
		Takes(&handlers.MessageRequest{}).
		SendsNothing(http.StatusNoContent, "deleted").
		Refuses(http.StatusForbidden, "somebody else wrote it").
		Refuses(http.StatusNotFound, "there is no such message in a chat the viewer is in")

	g.POST("/chats/:id/messages/:message_id/remove", h.Message.Remove, canWrite).
		Summary("Remove a message for oneself").
		Describe("Somebody else's, from an account the viewer did not want to hear from: gone "+
			"from the viewer's own view of the chat, and from their download. The others still "+
			"see it, and its author is not told. One's own is deleted instead, but in a chat on "+
			"Bluesky, where any message is removed, and Bluesky is told.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.MessageRequest{}).
		SendsNothing(http.StatusNoContent, "removed").
		Refuses(http.StatusConflict, "the viewer wrote it, in a chat not on Bluesky: delete it instead").
		Refuses(http.StatusNotFound, "there is no such message in a chat the viewer reads")

	g.POST("/chats/:id/messages/:message_id/translation", h.Message.Translate, canRead).
		Summary("Translate a message").
		Describe("Its words, in the language asked for, by a translator the server runs itself, "+
			"never one elsewhere, for a message is private; nothing of it is kept. Its language "+
			"is detected. Somebody's in the chat may ask, of a message they read. A server that "+
			"does not run translation-service answers 503.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.MessageTranslateRequest{}).
		Sends(http.StatusOK, handlers.MessageTranslation{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			"`language_unknown`, which language it is in cannot be told; `same_language`; or "+
				"`pair_unsupported`, no translator here has the two languages, or it has no words").
		Refuses(http.StatusNotFound, "there is no such message in a chat the viewer reads").
		Refuses(http.StatusTooManyRequests, "the reader has asked for too many lately").
		Sends(http.StatusServiceUnavailable, responses.Refusal{}, "`unavailable`, translation cannot be had now")

	g.PUT("/chats/:id/messages/:message_id/reaction", h.Reaction.Add, canWrite).
		Summary("React to a message").
		Describe("With one emoji, in place of the one the viewer had: one each. Sealed with the "+
			"chat's key, as a message is. Nobody here is told; the others see it with the message "+
			"(`reactions`). In a chat with people on other servers it goes to them too, on the "+
			"fediverse as a `Like` with the emoji, on Bluesky as Bluesky's own. Anybody's "+
			"message, one's own too.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ReactionAddRequest{}).
		SendsNothing(http.StatusNoContent, "reacted").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedEmoji).
		Refuses(http.StatusNotFound, "there is no such message in a chat the viewer reads")

	g.DELETE("/chats/:id/messages/:message_id/reaction", h.Reaction.Delete, canWrite).
		Summary("Take one's reaction off a message").
		Describe("On other servers too, where it went.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.MessageRequest{}).
		SendsNothing(http.StatusNoContent, "taken off, or there was none").
		Refuses(http.StatusNotFound, "there is no such message in a chat the viewer reads")

	// --- People ---

	g.GET("/people/:id", h.Person.Read, canRead).
		Summary("Whether the viewer may write to a person").
		Describe("`may` is true when a message from the viewer would reach them, in a chat or as "+
			"a request; never which choice they made. False for the viewer themselves, a block "+
			"either way, somebody who takes no messages, one who is not a person here or on the "+
			"fediverse, somebody on another server while the viewer has the fediverse off, and "+
			"somebody on Bluesky whom Bluesky does not let the viewer's own account write to. "+
			"For a profile to offer Message only where it may be written.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.PersonRequest{}).
		Sends(http.StatusOK, handlers.PersonResponse{})

	// --- Settings ---

	g.GET("/settings", h.Settings.Read, canRead).
		Summary("Who may message the viewer, and whether their messages go in downloads").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Sends(http.StatusOK, handlers.SettingsResponse{})

	g.PUT("/settings", h.Settings.Edit, canWrite).
		Summary("Choose who may message the viewer, and whether their messages go in downloads").
		Describe("`allow`, `in_downloads` or both; what is left out stays as it was, and with "+
			"neither the answer is 400. Chats they are in already stay as they are. "+
			"`in_downloads` lets the messages they write go in the downloads of the others in "+
			"their chats; it is false, and they are left out there, unless they say so.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.SettingsEditRequest{}).
		Sends(http.StatusOK, handlers.SettingsResponse{}).
		Refuses(http.StatusBadRequest, "neither choice, or one that is not offered")

	return doc
}
