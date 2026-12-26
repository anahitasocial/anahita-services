package bsky

import (
	"encoding/base64"
	"testing"
)

// token is a short token with the scope given, unsigned: only its middle
// is read.
func token(scope string) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"scope":"` + scope + `","sub":"did:plc:naomi"}`))
	return "eyJhbGciOiJFUzI1NksifQ." + payload + ".c2lnbmF0dXJl"
}

func TestOnlyAPasswordMadeForMessagesReachesThem(t *testing.T) {
	cases := map[string]bool{
		token("com.atproto.appPassPrivileged"): true,
		token("com.atproto.access"):            true,
		token("com.atproto.appPass"):           false,
		token(""):                              false,
		"not a token":                          false,
		"a.b%%.c":                              false,
	}
	for jwt, want := range cases {
		if got := AllowsMessages(jwt); got != want {
			t.Errorf("AllowsMessages(%q) = %v, want %v", jwt, got, want)
		}
	}
}
