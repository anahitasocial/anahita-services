package config

import (
	"anahita-libs/constants"
	"anahita-libs/getenv"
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
	// Where message-service answers them, with the messages a person
	// reports (anahita-web row 123).
	MessageHost string

	// The server's key, which seals the messages copied into a report: the
	// same as message-service's. Unset, messages cannot be reported.
	CryptBackend  string
	CryptLocalKey string
	AwsKmsKeyId   string
}

func NewConfig() *Config {
	config := &Config{
		Common:          settings.ReadCommon(),
		DomainName:      os.Getenv("DOMAIN_NAME"),
		ReasonsPath:     os.Getenv("REASONS_PATH"),
		ActivityPubHost: hostOr("ACTIVITYPUB_INTERNAL_HOST", "activitypub-service"),
		ATProtoHost:     hostOr("ATPROTO_INTERNAL_HOST", "atproto-service"),
		MessageHost:     hostOr("MESSAGE_INTERNAL_HOST", "message-service"),
		CryptBackend:    getenv.String("CRYPT_BACKEND", constants.CryptBackendLocal),
		CryptLocalKey:   os.Getenv("CRYPT_LOCAL_KEY"),
		AwsKmsKeyId:     os.Getenv("AWS_KMS_KEY_ID"),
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

func (config *Config) GetCryptBackend() string  { return config.CryptBackend }
func (config *Config) GetCryptLocalKey() string { return config.CryptLocalKey }
func (config *Config) GetAwsKmsKeyId() string   { return config.AwsKmsKeyId }

// CanSeal is whether the server's key is given: messages can be reported.
func (config *Config) CanSeal() bool {
	if config.CryptBackend == constants.CryptBackendKMS {
		return config.AwsKmsKeyId != ""
	}
	return config.CryptLocalKey != ""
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
