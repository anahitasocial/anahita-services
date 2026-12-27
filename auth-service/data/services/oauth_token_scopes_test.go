package services

import (
	"context"
	"testing"
	"time"

	"auth/data/entities"
	"auth/data/repositories"

	libs_constants "anahita-libs/constants"
)

// refreshWith refreshes a token holding `held` for a person of personType,
// presented by client, and returns the new pair's scopes as stored.
func refreshWith(t *testing.T, client *entities.OAuthClient, personType, held, requested string) (string, error) {
	t.Helper()
	user := entities.NewUser()
	user.ID = 7
	user.Enabled = true
	user.PersonType = personType
	store := &keptRefreshTokens{fakeRefreshTokens: fakeRefreshTokens{stored: &entities.OAuthRefreshToken{
		ID:        42,
		UserID:    7,
		ClientID:  client.ClientID,
		Scopes:    held,
		ExpiresAt: time.Now().Add(RefreshTokenLifetime),
	}}}
	svc := &OAuthService{
		Repos: &repositories.Repositories{
			OAuthRefreshTokens: store,
			Users:              oneUser{user: user},
			AuthLogs:           noAuthLogs{},
		},
		signer: &ctxSigner{},
	}
	if _, err := svc.RefreshTokenPair(context.Background(), "plaintext", client, requested); err != nil {
		return "", err
	}
	return store.added.Scopes, nil
}

// keptRefreshTokens keeps the token a refresh adds, to read its scopes.
type keptRefreshTokens struct {
	fakeRefreshTokens
	added *entities.OAuthRefreshToken
}

func (k *keptRefreshTokens) Add(t *entities.OAuthRefreshToken) (*entities.OAuthRefreshToken, error) {
	k.added = t
	return t, nil
}

func ownApp() *entities.OAuthClient {
	return &entities.OAuthClient{
		ClientID:    "anahita-web",
		FirstParty:  true,
		SkipConsent: true,
		Scopes: entities.StringSlice{
			"openid", "offline_access", "actors:read",
			libs_constants.OAuthScopeMessagesRead, libs_constants.OAuthScopeMessagesWrite,
			libs_constants.OAuthScopeOAuthRead,
		},
	}
}

// THE RULE THIS GUARDS (anahita-web roadmap row 249): a scope a release
// adds reaches Anahita's own apps at their next refresh, with no signing in
// again, and never more than the person may hold; any other app keeps what
// the person agreed to.
func TestARefreshGivesAnahitasOwnAppsTheirScopesAsTheyAreNow(t *testing.T) {
	held := "openid offline_access actors:read"

	got, err := refreshWith(t, ownApp(), libs_constants.PersonTypeRegistered, held, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := "openid offline_access actors:read messages:read messages:write"; got != want {
		t.Errorf("an own app's refresh: %q, want %q", got, want)
	}

	// A super administrator gets the administrators' scope too.
	got, _ = refreshWith(t, ownApp(), libs_constants.PersonTypeSuperAdmin, held, "")
	if want := "openid offline_access actors:read messages:read messages:write oauth:read"; got != want {
		t.Errorf("a super administrator's: %q, want %q", got, want)
	}

	// One who is no longer one loses it at the refresh.
	got, _ = refreshWith(t, ownApp(), libs_constants.PersonTypeRegistered, held+" oauth:read", "")
	if want := "openid offline_access actors:read messages:read messages:write"; got != want {
		t.Errorf("no longer a super administrator: %q, want %q", got, want)
	}

	// Asking for fewer still narrows, and a new scope may be asked for.
	got, _ = refreshWith(t, ownApp(), libs_constants.PersonTypeRegistered, held, "offline_access messages:read")
	if got != "offline_access messages:read" {
		t.Errorf("narrowed: %q", got)
	}
	if _, err := refreshWith(t, ownApp(), libs_constants.PersonTypeRegistered, held, "oauth:read"); err == nil {
		t.Error("a scope the person may not hold was given when asked for")
	}
}

func TestARefreshKeepsWhatAnyOtherAppWasGiven(t *testing.T) {
	held := "openid offline_access actors:read"

	// An app that shows the consent screen: the person agreed to `held`.
	asks := ownApp()
	asks.SkipConsent = false
	got, err := refreshWith(t, asks, libs_constants.PersonTypeRegistered, held, "")
	if err != nil {
		t.Fatal(err)
	}
	if got != held {
		t.Errorf("an app that asked: %q, want %q", got, held)
	}
	if _, err := refreshWith(t, asks, libs_constants.PersonTypeRegistered, held, "messages:read"); err == nil {
		t.Error("an app that asked was given a scope nobody agreed to")
	}

	// A third-party app, whatever its row says.
	other := ownApp()
	other.FirstParty = false
	if got, _ := refreshWith(t, other, libs_constants.PersonTypeRegistered, held, ""); got != held {
		t.Errorf("a third-party app: %q, want %q", got, held)
	}

	// An own app whose row allows nothing keeps what it had.
	emptied := ownApp()
	emptied.Scopes = entities.StringSlice{}
	if got, _ := refreshWith(t, emptied, libs_constants.PersonTypeRegistered, held, ""); got != held {
		t.Errorf("an emptied client row: %q, want %q", got, held)
	}
}
