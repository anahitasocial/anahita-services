package main

import (
	"context"
	"log"
	"time"

	"anahita-libs/constants"
	"anahita-libs/crypt"
	"anahita-libs/data"
	"anahita-libs/event"
	"anahita-libs/server"
	"anahita-libs/servicecalls"
	"anahita-libs/sessions"
	"anahita-libs/site"
	"message/cmd/api/handlers"
	"message/config"
	"message/data/repositories"
	"message/data/services"
	"message/seal"

	_ "github.com/go-sql-driver/mysql"
)

func main() {
	config := config.NewConfig()
	if err := config.Validate(); err != nil {
		log.Fatalf("config validation failed: %v", err)
	}

	// The server's key, which seals each chat's: refused at boot
	// when it cannot be had, never in the middle of a message.
	serverKey, err := crypt.NewCrypt(config)
	if err != nil {
		log.Fatalf("the server's key: %v", err)
	}

	// A photo, for a chat or a message, is up to 10 MB: what photo-service
	// and identity-image-service take, as nginx lets through.
	e := server.New(config.IsDev(), constants.ImageRequestBodyMaxSizeLimit)

	// Who asks, from the token: every route needs one.
	authorize, _ := server.SignIn(config)

	db, err := data.Open(config.GetDSN(), data.Pool{MaxOpen: 5, MaxIdle: 2})
	if err != nil {
		log.Fatalf("could not connect to the database: %v", err)
	}
	defer db.Close()

	// activitypub-service, asked who takes part in the fediverse.
	calls, err := servicecalls.NewClient(10 * time.Second)
	if err != nil {
		log.Fatalf("the client of the other services: %v", err)
	}

	env := &handlers.Env{
		Config:     config,
		Srv:        services.NewServices(config),
		Chats:      repositories.NewChats(db),
		Settings:   repositories.NewSettings(db),
		Photos:     repositories.NewPhotos(db),
		VoiceNotes: repositories.NewVoiceNotes(db),
		API:        site.FromEnv().APIURL,
		Keys:       seal.NewKeyring(serverKey),
		Limiter:    sessions.NewSession(config),
		// translation-service, for a message in another language.
		Translator: calls,
		// Connected when it first has something to tell.
		Announcer: event.NewLazyPublisher(config),
		Calls:     calls,
		Looking:   calls,
		Bluesky:   calls,
	}
	h := handlers.NewHandlers(env)

	// The photos that are nobody's any more, swept every ten minutes.
	go handlers.SweepPhotos(context.Background(), env)
	go handlers.SweepVanished(context.Background(), env)

	NewRoutes(h, authorize).Init(e)

	// A person purged takes their messages with them.
	go func() {
		if err := listen(h, config); err != nil {
			log.Panic(err)
		}
	}()

	// The messages somebody reports, for moderation-service, on a port
	// the gateway never routes.
	go func() {
		if err := servicecalls.Serve(h.Internal.Routes()); err != nil {
			log.Println("servicecalls:", err)
		}
	}()

	// Served until told to stop, then stopped gracefully: over mutual TLS,
	// to the gateway, while GRPC_TLS is on, so that no message crosses the
	// cluster's network in the clear (anahita-web roadmap row 248).
	server.RunOverTLS(e)
}
