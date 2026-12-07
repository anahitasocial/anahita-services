package main

import (
	"log"

	"anahita-libs/constants"
	"anahita-libs/event"
	"anahita-libs/server"
	"anahita-libs/sessions"
	"anthology/cmd/api/handlers"
	"anthology/cmd/api/permissions"
	"anthology/config"
	"anthology/data/services"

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

	h := handlers.NewHandlers(&handlers.Env{
		Config: config,
		Perms:  permissions.NewPermissions(),
		Srv:    services.NewServices(config),
		// Connected when there is first something to say: the service
		// starts whether the bus is up or not.
		Publisher: event.NewLazyPublisher(config),
		Limiter:   sessions.NewSession(config),
	})

	NewRoutes(h, authorize, setViewer).Init(e)

	// Served until told to stop, then stopped gracefully.
	server.Run(e)
}
