package config

import (
	"anahita-libs/settings"
	"errors"
	"log"
	"strings"
)

type Config struct {
	settings.Common
}

func NewConfig() *Config {
	return &Config{
		Common: settings.ReadCommon(),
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
