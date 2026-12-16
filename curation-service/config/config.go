package config

import (
	"anahita-libs/getenv"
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
	// How often a recorded timeline may be gathered again
	// (CURATION_RECORDING_EVERY: "hourly", "daily", or both, as
	// "hourly,daily", the default): hourly where it may. Empty, nothing is
	// recorded.
	RecordingEvery []string
	// How many days each Record runs at most (CURATION_RECORDING_DAYS, 10
	// by default).
	RecordingDays int
	// How far back a recorded timeline's start may be, in days
	// (CURATION_RECORDING_BACK_DAYS, 30 by default).
	RecordingBackDays int
}

func NewConfig() *Config {
	return &Config{
		Common:            settings.ReadCommon(),
		DomainName:        os.Getenv("DOMAIN_NAME"),
		RecordingEvery:    recordingEvery(getenv.String("CURATION_RECORDING_EVERY", "hourly,daily")),
		RecordingDays:     getenv.Int("CURATION_RECORDING_DAYS", 10),
		RecordingBackDays: getenv.Int("CURATION_RECORDING_BACK_DAYS", 30),
	}
}

// recordingEvery reads the intervals allowed, in their order, each once:
// "hourly" and "daily" alone; anything else is left out, and "none" or
// "off" allows none.
func recordingEvery(value string) []string {
	allowed := []string{}
	seen := map[string]bool{}
	for _, each := range strings.Split(value, ",") {
		each = strings.ToLower(strings.TrimSpace(each))
		if (each == "hourly" || each == "daily") && !seen[each] {
			seen[each] = true
			allowed = append(allowed, each)
		}
	}
	return allowed
}

func (config *Config) Validate() error {
	missingFields := config.Missing(settings.CookieKey, settings.FileService,
		settings.GraphService, settings.OAuthIssuer,
		settings.OAuthJWKS, settings.Amqp, settings.Database)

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

func (config *Config) GetRecordingEvery() []string { return config.RecordingEvery }
func (config *Config) GetRecordingDays() int       { return config.RecordingDays }
func (config *Config) GetRecordingBackDays() int   { return config.RecordingBackDays }
