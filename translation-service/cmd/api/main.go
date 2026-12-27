package main

import (
	"log"
	"net/http"
	"strings"

	"translation/cmd/api/handlers"
	"translation/config"
	"translation/data/services"
	"translation/detect"
	"translation/providers"

	"anahita-libs/constants"
	"anahita-libs/policy"
	"anahita-libs/server"
	"anahita-libs/servicecalls"
	"anahita-libs/sessions"

	"github.com/labstack/echo/v4"
)

func main() {
	config := config.NewConfig()
	if err := config.Validate(); err != nil {
		log.Fatalf("config validation failed: %v", err)
	}

	e := server.New(config.IsDev(), constants.RequestBodyMaxSizeLimit)

	// Who asks, from the token. Every route needs one.
	authorize, _ := server.SignIn(config)

	// Where translations are kept. Without it each would be made again for
	// every reader: the service does not start.
	cache, err := sessions.NewCache(config)
	if err != nil {
		log.Fatalf("could not reach the cache: %v", err)
	}

	var list []providers.Provider
	for _, name := range config.Providers {
		switch name {
		case "bergamot":
			list = append(list, providers.NewBergamot(providers.BergamotSettings{
				Server:  config.BergamotServer,
				Dir:     config.BergamotDir,
				Helper:  config.BergamotHelper,
				Workers: config.BergamotWorkers,
			}))
		case "deepl":
			list = append(list, providers.NewDeepL(config.DeepLKey, config.DeepLURL))
		}
	}
	chain := providers.NewChain(list...)
	if len(list) > 0 {
		log.Printf("translation: providers %s", strings.Join(chain.Names(), ", "))
	}

	hEnv := &handlers.Env{
		Config:      config,
		Srv:         services.NewServices(config),
		Translator:  chain,
		Detector:    &detect.Detector{},
		Cache:       cache,
		Limiter:     sessions.NewSession(config),
		MembersOnly: policy.MembersOnly(),
	}

	if len(list) == 0 {
		// No provider: every route answers 404, as where the service is
		// not run at all.
		authorize = func(echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error { return c.NoContent(http.StatusNotFound) }
		}
	}

	all := handlers.NewHandlers(hEnv)
	NewRoutes(all, authorize).Init(e)

	// message-service's calls, for messages (anahita-web row 254), on a
	// port the gateway never routes.
	go func() {
		if err := servicecalls.Serve(all.Internal.Routes()); err != nil {
			log.Println("servicecalls:", err)
		}
	}()

	// Served until told to stop, then stopped gracefully.
	server.Run(e)
}
