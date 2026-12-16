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
	// How often a timeline being recorded may be gathered again, what its
	// maker picks among (CURATION_RECORDING_EVERY: "hourly", "daily", or
	// both, as "hourly,daily", the default). Empty, nothing is recorded.
	RecordingEvery []string
	// How far ahead a recording timeline's end may be, in days
	// (CURATION_RECORDING_DAYS, 10 by default).
	RecordingDays int
}

func NewConfig() *Config {
	return &Config{
		Common:         settings.ReadCommon(),
		DomainName:     os.Getenv("DOMAIN_NAME"),
		RecordingEvery: recordingEvery(getenv.String("CURATION_RECORDING_EVERY", "hourly,daily")),
		RecordingDays:  getenv.Int("CURATION_RECORDING_DAYS", 10),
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
