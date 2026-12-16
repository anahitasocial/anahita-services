package main

import (
	"context"
	"log"

	"anahita-libs/constants"
	"anahita-libs/data"
	"anahita-libs/event"
	"anahita-libs/server"
	"anahita-libs/sessions"
	"curation/cmd/api/handlers"
	"curation/cmd/api/permissions"
	"curation/config"
	"curation/data/repositories"
	"curation/data/services"

	_ "github.com/go-sql-driver/mysql"
)

func main() {
	config := config.NewConfig()
	if err := config.Validate(); err != nil {
		log.Fatalf("config validation failed: %v", err)
	}

	e := server.New(config.IsDev(), constants.RequestBodyMaxSizeLimit)

	// Who asks, from the token: authorize refuses a request with none,
	// setViewer lets it through.
	authorize, setViewer := server.SignIn(config)

	db, err := data.Open(config.GetDSN(), data.Pool{MaxOpen: 5, MaxIdle: 2})
	if err != nil {
		log.Fatalf("could not connect to the database: %v", err)
	}
	defer db.Close()

	h := handlers.NewHandlers(&handlers.Env{
		Config: config,
		Perms:  permissions.NewPermissions(),
		Srv:    services.NewServices(config),
		// Connected when there is first something to say: the service
		// starts whether the bus is up or not.
		Publisher: event.NewLazyPublisher(config),
		Limiter:   sessions.NewSession(config),
		// The timelines being recorded, gathered again every minute that
		// one is due, in one copy at a time (recording.go).
		Recordings: repositories.NewRecordings(db),
	})
	go h.Timeline.Record(context.Background())

	NewRoutes(h, authorize, setViewer).Init(e)

	// Served until told to stop, then stopped gracefully.
	server.Run(e)
}
