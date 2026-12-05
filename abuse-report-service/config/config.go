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

	DomainName string

	// ReasonsPath is an installation's own list of reasons for reporting.
	// Unset, the list built into the service is used. See data/reasons.
	ReasonsPath string

	// Where activitypub-service and atproto-service answer the
	// installation's own calls (servicecalls), to send a report on to
	// another server (roadmap row 177). Their service names unless set.
	ActivityPubHost string
	ATProtoHost     string
}

func NewConfig() *Config {
	config := &Config{
		Common:          settings.ReadCommon(),
		DomainName:      os.Getenv("DOMAIN_NAME"),
		ReasonsPath:     os.Getenv("REASONS_PATH"),
		ActivityPubHost: hostOr("ACTIVITYPUB_INTERNAL_HOST", "activitypub-service"),
		ATProtoHost:     hostOr("ATPROTO_INTERNAL_HOST", "atproto-service"),
	}

	return config
}

func (config *Config) Validate() error {
	missingFields := config.Missing(settings.Database, settings.CookieKey, settings.FileService,
		settings.GraphService, settings.Amqp, settings.OAuthIssuer,
		settings.OAuthJWKS)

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

func (config *Config) GetReasonsPath() string {
	return config.ReasonsPath
}

// hostOr is a host from the environment, or the service's own name.
func hostOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
