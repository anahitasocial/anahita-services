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
		"Direct messages between people here: chats of two, or of up to 10 with admins and "+
			"an invite link, each message kept encrypted under its chat's own key (messages.md). "+
			"Who may write to somebody is their choice; anybody else's message waits as a request.").Federates(apidoc.Here)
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
			"`state=request` lists the requests waiting for the viewer instead.").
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
			"who takes no messages, refuses the whole. 20 new chats an hour.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ChatAddRequest{}).
		Sends(http.StatusCreated, handlers.ChatResponse{}).
		Sends(http.StatusOK, handlers.ChatResponse{}, "written in the chat there is").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			handlers.RefusedPeople, handlers.RefusedLength, handlers.RefusedPost, handlers.RefusedName).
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
		Takes(&handlers.ChatEditRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedName, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/chats/:id/avatar", h.Chat.AvatarAdd, canWrite).
		Summary("Give a chat a photo").
		Describe("An admin's, in a chat of three or more, in place of any it had: a picture "+
			"in the form's `avatar` field, up to 10 MB and 50 million pixels, stored in the sizes "+
			"a profile photo is. Seen by its followers alone, at addresses that last a short while.").
		Viewer(apidoc.SignedIn).
		Scope(write).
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
			"with the chats begun, 20 an hour.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.FollowersAddRequest{}).
		Sends(http.StatusOK, handlers.ChatResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			handlers.RefusedPeople, handlers.RefusedFull, handlers.RefusedDirect).
		Sends(http.StatusForbidden, responses.Refusal{}, handlers.RefusedCannotMessage).
		Refuses(http.StatusNotFound, "the viewer is not in it").
		Refuses(http.StatusTooManyRequests, "the viewer began or added to 20 chats in the last hour")

	g.DELETE("/chats/:id/followers/:person_id", h.Chat.FollowerRemove, canWrite).
		Summary("Take somebody out of a chat").
		Describe("An admin's, for anybody in it, asked, or asking to join; one leaves oneself "+
			"instead. Nothing more of it reaches them, and they are not told.").
		Viewer(apidoc.SignedIn).
		Scope(write).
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
		Takes(&handlers.ChatRequest{}).
		Sends(http.StatusCreated, handlers.InviteResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedDirect).
		Refuses(http.StatusForbidden, "the viewer is not one of its admins").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.DELETE("/chats/:id/invite", h.Chat.InviteDelete, canWrite).
		Summary("End a chat's invite link").
		Viewer(apidoc.SignedIn).
		Scope(write).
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
			"key, so that its messages can never be read again, in backups too.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ChatRequest{}).
		SendsNothing(http.StatusNoContent, "left").
		Refuses(http.StatusConflict, "the viewer has not accepted it").
		Refuses(http.StatusNotFound, "the viewer is not in it")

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
		Describe("Words, up to 1,000 characters, a post shared, or both. Answering a request "+
			"accepts it. In a chat of two, a block either way refuses it. 30 a minute.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.MessageAddRequest{}).
		Sends(http.StatusCreated, handlers.MessageResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedLength, handlers.RefusedPost).
		Sends(http.StatusForbidden, responses.Refusal{}, handlers.RefusedCannotMessage).
		Refuses(http.StatusNotFound, "the viewer is not in it").
		Refuses(http.StatusTooManyRequests, "the viewer wrote 30 messages in the last minute")

	g.DELETE("/chats/:id/messages/:message_id", h.Message.Delete, canWrite).
		Summary("Delete a message").
		Describe("One of the viewer's own, for everybody.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.MessageRequest{}).
		SendsNothing(http.StatusNoContent, "deleted").
		Refuses(http.StatusForbidden, "somebody else wrote it").
		Refuses(http.StatusNotFound, "there is no such message in a chat the viewer is in")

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
