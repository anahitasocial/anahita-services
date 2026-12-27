package main

import (
	"anahita-libs/crypt"
	"anahita-libs/data"
	"anahita-libs/event"
	"anahita-libs/server"
	"anahita-libs/servicecalls"
	"log"
	"time"

	"moderation/cmd/api/handlers"
	"moderation/cmd/api/permissions"
	"moderation/config"
	an_abuse "moderation/constants"
	"moderation/data/reasons"
	"moderation/data/repositories"
	"moderation/data/services"

	"anahita-libs/constants"
	"anahita-libs/sessions"
	"anahita-libs/site"

	_ "github.com/go-sql-driver/mysql"
)

func main() {
	config := config.NewConfig()
	if err := config.Validate(); err != nil {
		log.Fatalf("config validation failed: %v", err)
	}

	e := server.New(config.IsDev(), constants.RequestBodyMaxSizeLimit)

	db, err := data.Open(config.GetDSN(), data.Pool{MaxOpen: 10, MaxIdle: 5})
	if err != nil {
		log.Fatalf("could not connect to the database: %v", err)
	}

	// Who asks, from the token: authorize refuses a request with none,
	// setViewer lets it through.
	authorize, _ := server.SignIn(config)

	// Reports sent on to other servers go through the services that speak
	// to them, which may take a while to answer (roadmap row 177).
	elsewhere, err := servicecalls.NewClient(30 * time.Second)
	if err != nil {
		log.Fatal(err)
	}

	hEnv := &handlers.Env{
		Config:    config,
		Perms:     permissions.NewPermissions(),
		Repos:     repositories.NewRepositories(db),
		Srv:       services.NewServices(config),
		Reasons:   reasons.NewSource(config.GetReasonsPath()),
		Limiter:   sessions.NewSession(config),
		Elsewhere: elsewhere,
		// Connects when it first has an appeal's answer to tell of.
		Publisher: event.NewLazyPublisher(config),
		// The messages somebody reports, from message-service (anahita-web
		// row 123).
		Messages: elsewhere,
		API:      site.FromEnv().APIURL,
	}
	// Their copy is sealed under the server's key; without it, messages
	// cannot be reported, and the rest goes on.
	if config.CanSeal() {
		if hEnv.Seal, err = crypt.NewCrypt(config); err != nil {
			log.Fatalf("the server's key: %v", err)
		}
	} else {
		log.Println("abuse report: no server key (CRYPT_LOCAL_KEY): messages cannot be reported")
	}
	h := handlers.NewHandlers(hEnv)

	// Fail at start-up, not at the first report, if the installation's own
	// reasons file is unusable. The service still runs, on the built-in
	// list, and the log has already said why.
	log.Printf("reasons: %d in force", len(hEnv.Reasons.Catalogue().Reasons))

	go func() {
		if err := startEventListener(h, config); err != nil {
			log.Panic(err)
		}
	}()

	go forgetOldAddresses(hEnv.Repos)

	NewRoutes(h, authorize).Init(e)

	// Reports other servers sent, from activitypub-service, on a port the
	// gateway never routes (roadmap row 177).
	go func() {
		if err := servicecalls.Serve(h.Internal.Routes()); err != nil {
			log.Println("servicecalls:", err)
		}
	}()

	// Served until told to stop, then stopped gracefully.
	server.Run(e)
}

// forgetOldAddresses blanks the network address on reports older than
// AddressRetentionDays, at start-up and then hourly.
//
// It runs in every replica. They all issue the same statement, which changes
// nothing the second time, so there is nothing to coordinate.
func forgetOldAddresses(repos *repositories.Repositories) {
	for {
		cutoff := time.Now().AddDate(0, 0, -an_abuse.AddressRetentionDays)

		blanked, err := repos.Cases.ForgetAddresses(cutoff)
		if err != nil {
			log.Println("abuse report: could not blank old network addresses:", err)
		} else if blanked > 0 {
			log.Printf("abuse report: blanked the network address on %d report(s) older than %d days",
				blanked, an_abuse.AddressRetentionDays)
		}

		time.Sleep(time.Hour)
	}
}
