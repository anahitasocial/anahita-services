package config

import (
	"anahita-libs/settings"
	"errors"
	"log"
	"os"
	"strings"
)

type Config struct {
	settings.Common
	// For the session store, which counts posts put in (its cookies are
	// not used here).
	DomainName string
}

func NewConfig() *Config {
	return &Config{
		Common:     settings.ReadCommon(),
		DomainName: os.Getenv("DOMAIN_NAME"),
	}
}

func (config *Config) Validate() error {
	missingFields := config.Missing(settings.CookieKey, settings.FileService,
		settings.GraphService, settings.OAuthIssuer,
		settings.OAuthJWKS, settings.Amqp)

	if len(missingFields) > 0 {
		return errors.New("missing fields: " + strings.Join(missingFields, ", "))
	}

	return nil
}

func (config *Config) MustValidate() {
	if err := config.Validate(); err != nil {
		log.Fatal(err)
	}
}

func (config *Config) GetDomainName() string {
	return config.DomainName
}
