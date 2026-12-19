package federation

import (
	"testing"
	"time"
)

func TestAServersNameAsItIsKept(t *testing.T) {
	for typed, want := range map[string]string{
		"Mastodon.Example":                 "mastodon.example",
		" mastodon.example. ":              "mastodon.example",
		"https://mastodon.example/users/a": "mastodon.example",
		"http://mastodon.example:8080/x":   "mastodon.example",
		"@alice@mastodon.example":          "mastodon.example",
		"alice@mastodon.example":           "mastodon.example",
		"":                                 "",
	} {
		if got := CleanDomain(typed); got != want {
			t.Errorf("%q: %q, want %q", typed, got, want)
		}
	}
}

// blocksRemembering is Blocks with these lists remembered, as if just read.
func blocksRemembering(lists *blockLists, own ...string) *Blocks {
	repo := (&Blocks{}).WithOwn(own...)
	for _, list := range []*map[string]bool{&lists.refused, &lists.limited, &lists.allowed} {
		if *list == nil {
			*list = map[string]bool{}
		}
	}
	repo.lists, repo.readAt = lists, time.Now()
	return repo
}

// Refused, limited, and neither; a name covers every name under it.
func TestServersRefusedAndLimited(t *testing.T) {
	repo := blocksRemembering(&blockLists{
		refused: map[string]bool{"spam.example": true},
		limited: map[string]bool{"loud.example": true},
	})
	for domain, want := range map[string][3]bool{
		// blocked, refused, limited
		"spam.example":        {true, true, false},
		"social.spam.example": {true, true, false},
		"loud.example":        {false, false, true},
		"social.loud.example": {false, false, true},
		"fine.example":        {false, false, false},
		"":                    {false, false, false},
	} {
		got := [3]bool{repo.IsBlocked(domain), repo.IsRefused(domain), repo.IsLimited(domain)}
		if got != want {
			t.Errorf("%q: %v, want %v", domain, got, want)
		}
	}
	if got := repo.Limited(); len(got) != 1 || got[0] != "loud.example" {
		t.Errorf("limited %v", got)
	}
}

// With only the allowed federated with, the rest is blocked, though not
// refused, and never this server itself; a refusal under an allowed name
// stands.
func TestOnlyChosenServers(t *testing.T) {
	repo := blocksRemembering(&blockLists{
		refused: map[string]bool{"spam.school.example": true},
		allowed: map[string]bool{"school.example": true, "bsky.app": true},
		only:    true,
	}, "here.example", "https://api.here.example")
	for domain, want := range map[string][2]bool{
		// blocked, refused
		"school.example":        {false, false},
		"social.school.example": {false, false},
		"spam.school.example":   {true, true},
		"bsky.app":              {false, false},
		"cdn.bsky.app":          {false, false},
		"elsewhere.example":     {true, false},
		"here.example":          {false, false},
		"api.here.example":      {false, false},
		"media.here.example":    {false, false},
	} {
		got := [2]bool{repo.IsBlocked(domain), repo.IsRefused(domain)}
		if got != want {
			t.Errorf("%q: %v, want %v", domain, got, want)
		}
	}

	// Switched off, the list says nothing.
	repo.lists.only = false
	if repo.IsBlocked("elsewhere.example") {
		t.Error("blocked with the switch off")
	}
}
