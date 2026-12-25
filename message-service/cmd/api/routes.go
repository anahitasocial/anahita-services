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
		"Direct messages between people here: conversations of two, or of a few, each message "+
			"kept encrypted under its conversation's own key (messages.md). Who may write to "+
			"somebody is their choice; anybody else's message waits as a request.").Federates(apidoc.Here)
	api := doc.On(e)

	// Every route needs a token, and the token the scope it names: no app
	// given anything else reads or sends messages (docs/oauth.md).
	read := libs_constants.OAuthScopeMessagesRead
	write := libs_constants.OAuthScopeMessagesWrite
	canRead := middleware.RequireScope(read)
	canWrite := middleware.RequireScope(write)

	h := r.handler
	g := api.Group("messages", r.authorize)

	// --- Conversations ---

	g.GET("/conversations", h.Conversation.Browse, canRead).
		Summary("The viewer's conversations").
		Describe("Newest message first, each with the others in it and its newest message. "+
			"`state=request` lists the requests waiting for the viewer instead.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.ConversationsBrowseRequest{}).
		Sends(http.StatusOK, responses.List[*handlers.ConversationResponse]{})

	g.POST("/conversations", h.Conversation.Add, canWrite).
		Summary("Write to people").
		Describe("Begins a conversation with one to nine people here, with its first message; "+
			"when there is one with exactly these people already, writes in it (200). Each is in "+
			"it or asked, by their own choice of who may message them: people they follow (the "+
			"default), and their followers, anyone, or nobody. A block either way, or somebody "+
			"who takes no messages, refuses the whole. 20 new conversations an hour.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ConversationAddRequest{}).
		Sends(http.StatusCreated, handlers.ConversationResponse{}).
		Sends(http.StatusOK, handlers.ConversationResponse{}, "written in the conversation there is").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			handlers.RefusedPeople, handlers.RefusedLength, handlers.RefusedPost).
		Sends(http.StatusForbidden, responses.Refusal{}, handlers.RefusedCannotMessage).
		Refuses(http.StatusTooManyRequests, "the viewer began 20 conversations in the last hour")

	g.GET("/conversations/:id", h.Conversation.Read, canRead).
		Summary("One conversation").
		Describe("Without its messages, which are read with `GET /messages/conversations/{id}/messages`.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.ConversationRequest{}).
		Sends(http.StatusOK, handlers.ConversationResponse{}).
		Refuses(http.StatusNotFound, "the viewer is not in it, or declined or left it")

	g.POST("/conversations/:id/accept", h.Conversation.Accept, canWrite).
		Summary("Accept a request").
		Describe("The viewer is in the conversation from now, and is told of each message.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ConversationRequest{}).
		SendsNothing(http.StatusNoContent, "accepted").
		Refuses(http.StatusConflict, "it is not a request").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/conversations/:id/decline", h.Conversation.Decline, canWrite).
		Summary("Decline a request").
		Describe("Gone from the viewer's list, and nothing more of it reaches them. Whoever wrote "+
			"is not told.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ConversationRequest{}).
		SendsNothing(http.StatusNoContent, "declined").
		Refuses(http.StatusConflict, "it is not a request").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/conversations/:id/leave", h.Conversation.Leave, canWrite).
		Summary("Leave a conversation").
		Describe("Nothing more of it reaches the viewer. Once nobody is in it, it is deleted, "+
			"with its key, so that its messages can never be read again, in backups too.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ConversationRequest{}).
		SendsNothing(http.StatusNoContent, "left").
		Refuses(http.StatusConflict, "the viewer has not accepted it").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/conversations/:id/read", h.Conversation.MarkRead, canWrite).
		Summary("Mark as read").
		Describe("As far as a message. The viewer's alone: nobody else is told.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ReadRequest{}).
		SendsNothing(http.StatusNoContent, "marked").
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.GET("/unread", h.Conversation.Unread, canRead).
		Summary("What waits").
		Describe("How many conversations have a message the viewer has not read, and how many "+
			"requests wait for them.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Sends(http.StatusOK, handlers.UnreadResponse{})

	// --- Messages ---

	g.GET("/conversations/:id/messages", h.Message.Browse, canRead).
		Summary("A conversation's messages").
		Describe("Newest first, but those of anybody the viewer blocks; `before` a message's id "+
			"for the page before it.").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Takes(&handlers.MessagesBrowseRequest{}).
		Sends(http.StatusOK, handlers.MessagesResponse{}).
		Refuses(http.StatusNotFound, "the viewer is not in it")

	g.POST("/conversations/:id/messages", h.Message.Add, canWrite).
		Summary("Write in a conversation").
		Describe("Words, up to 1,000 characters, a post shared, or both. Answering a request "+
			"accepts it. In a conversation of two, a block either way refuses it. 30 a minute.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.MessageAddRequest{}).
		Sends(http.StatusCreated, handlers.MessageResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, handlers.RefusedLength, handlers.RefusedPost).
		Sends(http.StatusForbidden, responses.Refusal{}, handlers.RefusedCannotMessage).
		Refuses(http.StatusNotFound, "the viewer is not in it").
		Refuses(http.StatusTooManyRequests, "the viewer wrote 30 messages in the last minute")

	g.DELETE("/conversations/:id/messages/:message_id", h.Message.Delete, canWrite).
		Summary("Delete a message").
		Describe("One of the viewer's own, for everybody.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.MessageRequest{}).
		SendsNothing(http.StatusNoContent, "deleted").
		Refuses(http.StatusForbidden, "somebody else wrote it").
		Refuses(http.StatusNotFound, "there is no such message in a conversation the viewer is in")

	// --- Settings ---

	g.GET("/settings", h.Settings.Read, canRead).
		Summary("Who may message the viewer, and whether their messages go in downloads").
		Viewer(apidoc.SignedIn).
		Scope(read).
		Sends(http.StatusOK, handlers.SettingsResponse{})

	g.PUT("/settings", h.Settings.Edit, canWrite).
		Summary("Choose who may message the viewer, and whether their messages go in downloads").
		Describe("`allow`, `in_downloads` or both; what is left out stays as it was, and with "+
			"neither the answer is 400. Conversations they are in already stay as they are. "+
			"`in_downloads` lets the messages they write go in the downloads of the others in "+
			"their conversations; it is false, and they are left out there, unless they say so.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.SettingsEditRequest{}).
		Sends(http.StatusOK, handlers.SettingsResponse{}).
		Refuses(http.StatusBadRequest, "neither choice, or one that is not offered")

	return doc
}
