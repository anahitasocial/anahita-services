package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"

	"anahita-libs/settings"
)

// The providers that may be named in TRANSLATION_PROVIDERS. Bergamot is
// added with its Node helper (plans/translation.md, phase 3).
var known = []string{"deepl"}

type Config struct {
	settings.Common

	// Providers are the providers to use, in the order they are tried:
	// TRANSLATION_PROVIDERS, separated by commas.
	Providers []string
	// DeepLKey is DeepL's key: DEEPL_API_KEY. A free key ends in ":fx".
	DeepLKey string
	// DeepLURL is another address for DeepL's API, for a test: DEEPL_URL.
	// Unset, the one the key says.
	DeepLURL string

	DomainName string
}

func NewConfig() *Config {
	config := &Config{
		Common:   settings.ReadCommon(),
		DeepLKey: strings.TrimSpace(os.Getenv("DEEPL_API_KEY")),
		DeepLURL: strings.TrimSpace(os.Getenv("DEEPL_URL")),

		DomainName: os.Getenv("DOMAIN_NAME"),
	}
	for _, name := range strings.Split(os.Getenv("TRANSLATION_PROVIDERS"), ",") {
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "" && !slices.Contains(config.Providers, name) {
			config.Providers = append(config.Providers, name)
		}
	}
	return config
}

// Validate refuses to start on a provider named that there is none of, a
// mistake to be said at once. A provider that cannot run is left out, and
// said in the log: DeepL with no key. With none left, the service answers
// 404, and the web app shows no Translate.
func (config *Config) Validate() error {
	missing := config.Missing(settings.CookieKey, settings.Valkey, settings.GraphService,
		settings.OAuthIssuer, settings.OAuthJWKS)
	if len(missing) > 0 {
		return errors.New("missing fields: " + strings.Join(missing, ", "))
	}

	var usable []string
	for _, name := range config.Providers {
		switch {
		case !slices.Contains(known, name):
			return fmt.Errorf("TRANSLATION_PROVIDERS: no provider is called %q; there are %s",
				name, strings.Join(known, ", "))
		case name == "deepl" && config.DeepLKey == "":
			log.Println("translation: DeepL is left out: DEEPL_API_KEY is empty")
		default:
			usable = append(usable, name)
		}
	}
	config.Providers = usable
	if len(usable) == 0 {
		log.Println("translation: no provider; nothing is translated")
	}
	return nil
}

func (config *Config) GetDomainName() string {
	return config.DomainName
}
