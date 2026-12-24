package handlers

import (
	"context"

	"abusereport/cmd/api/permissions"
	"abusereport/config"
	"abusereport/data/reasons"
	"abusereport/data/repositories"
	"abusereport/data/services"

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
	// What the installation's own services ask, on servicecalls.Port.
	Internal *internalHandler
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{
		Reasons:  &reasonsHandler{env},
		Reports:  &reportsHandler{env},
		Cases:    &casesHandler{env},
		Appeals:  &appealsHandler{env},
		Events:   &eventsHandler{env},
		Internal: &internalHandler{env},
	}
}
