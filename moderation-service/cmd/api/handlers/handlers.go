package handlers

import (
	"context"

	"anahita-libs/crypt"

	"moderation/cmd/api/permissions"
	"moderation/config"
	"moderation/data/reasons"
	"moderation/data/repositories"
	"moderation/data/services"

	"anahita-libs/event"
	"anahita-libs/ratelimit"
	"anahita-libs/servicecalls"
)

// ReportSender sends a report on to another server, through the service
// that speaks to it (servicecalls), and answers where it went.
type ReportSender interface {
	SendReport(ctx context.Context, host string, report servicecalls.Report) (string, error)
}

type Env struct {
	Config  *config.Config
	Perms   *permissions.Permissions
	Repos   *repositories.Repositories
	Srv     *services.Services
	Reasons *reasons.Source
	// Limiter counts reports per reporter. Valkey, through the session store.
	Limiter ratelimit.Counter
	// Elsewhere sends a report on, at the reporter's choice (row 177).
	Elsewhere ReportSender
	// Publisher tells of an appeal's answer (roadmap row 158 of
	// anahita-web). Nil sends nothing.
	Publisher Announcer
	// Messages reads the messages somebody reports, from message-service
	// (anahita-web row 123).
	Messages MessageReader
	// Seal keeps the copy of them, under the server's key. Nil when the
	// key is not given: messages cannot be reported.
	Seal crypt.Crypt
	// The API's own address, which a report's photos are read at
	// (site.Addresses.APIURL); "" in a test.
	API string
}

// MessageReader reads the messages a person reports, as they read them.
type MessageReader interface {
	Messages(ctx context.Context, host string, asked servicecalls.MessagesAsked) (servicecalls.Excerpt, error)
}

// Announcer sends an event to the bus.
type Announcer interface {
	Publish(payload *event.EventPayload, routingKey string) error
}

type Handlers struct {
	Reasons *reasonsHandler
	Reports *reportsHandler
	Cases   *casesHandler
	Appeals *appealsHandler
	Events  *eventsHandler
	// What administrators have done (roadmap row 232 of anahita-web).
	ModerationLog *moderationLogHandler
	// What the installation's own services ask, on servicecalls.Port.
	Internal *internalHandler
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{
		Reasons:       &reasonsHandler{env},
		Reports:       &reportsHandler{env},
		Cases:         &casesHandler{env},
		Appeals:       &appealsHandler{env},
		Events:        &eventsHandler{env},
		ModerationLog: &moderationLogHandler{env},
		Internal:      &internalHandler{env},
	}
}
