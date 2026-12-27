package config

import (
	"errors"
	"os"
	"strings"

	"anahita-libs/constants"
	"anahita-libs/getenv"
	"anahita-libs/settings"
)

type Config struct {
	settings.Common
	// For the session store, which counts messages sent (its cookies are
	// not used here).
	DomainName string

	// The server's key, which seals each chat's key
	// (anahita-libs/crypt): the same as auth-service's, activitypub-service's
	// and atproto-service's.
	CryptBackend  string
	CryptLocalKey string
	AwsKmsKeyId   string

	// activitypub-service, asked which people here have turned on the
	// fediverse before they are in a chat with somebody on another server
	// (roadmap row 123, phase 2).
	ActivityPubHost string
	// atproto-service, told when somebody here has Anahita open, for
	// their chats on Bluesky to be read often (roadmap row 123, phase 5).
	AtprotoHost string
	// translation-service, asked for a message's words in another language
	// and their language (roadmap row 254). A server that does not run it
	// answers nothing there, and its messages say no language.
	TranslationHost string
}

func NewConfig() *Config {
	return &Config{
		Common:          settings.ReadCommon(),
		DomainName:      os.Getenv("DOMAIN_NAME"),
		CryptBackend:    getenv.String("CRYPT_BACKEND", constants.CryptBackendLocal),
		CryptLocalKey:   os.Getenv("CRYPT_LOCAL_KEY"),
		AwsKmsKeyId:     os.Getenv("AWS_KMS_KEY_ID"),
		ActivityPubHost: getenv.String("ACTIVITYPUB_INTERNAL_HOST", "activitypub-service"),
		AtprotoHost:     getenv.String("ATPROTO_INTERNAL_HOST", "atproto-service"),
		TranslationHost: getenv.String("TRANSLATION_INTERNAL_HOST", "translation-service"),
	}
}

// Validate refuses to start without what every message needs: the
// database, the graph (who follows and blocks whom), the bus (who is
// told) and the server's key. No message is kept that cannot be sealed.
func (config *Config) Validate() error {
	missing := config.Missing(settings.CookieKey, settings.GraphService,
		settings.FileService, settings.OAuthIssuer, settings.OAuthJWKS,
		settings.Amqp, settings.Database)

	switch config.CryptBackend {
	case constants.CryptBackendLocal:
		if config.CryptLocalKey == "" {
			missing = append(missing, "CRYPT_LOCAL_KEY")
		}
	case constants.CryptBackendKMS:
		if config.AwsKmsKeyId == "" {
			missing = append(missing, "AWS_KMS_KEY_ID")
		}
	}

	if len(missing) > 0 {
		return errors.New("missing fields: " + strings.Join(missing, ", "))
	}
	return nil
}

func (config *Config) GetDomainName() string    { return config.DomainName }
func (config *Config) GetCryptBackend() string  { return config.CryptBackend }
func (config *Config) GetCryptLocalKey() string { return config.CryptLocalKey }
func (config *Config) GetAwsKmsKeyId() string   { return config.AwsKmsKeyId }
