// Package providers holds what translates: Bergamot, run by the server
// itself, and DeepL, with a key, behind one interface (plans/translation.md).
// Another provider is a file of its own, with nothing else changed.
package providers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"
)

// Provider translates a post's texts, marked up as package pieces makes
// them: the tags it is given are in its answer, in their places.
type Provider interface {
	// Name is what the answer says made it: "bergamot", "deepl".
	Name() string
	// Languages are those it translates from and into, as language tags
	// without a region ("fr", "pt").
	Languages(ctx context.Context) (Languages, error)
	// Translate answers with one translation for each text, in order. from
	// and to are tags as a post keeps them, a region included where one is
	// given ("pt-BR").
	Translate(ctx context.Context, texts []string, from, to string) ([]string, error)
	// Local is whether the server runs it itself, so that nothing leaves
	// the server: a post that is not open to everybody goes to such a
	// provider alone.
	Local() bool
}

// Languages are what a provider translates from and into. Any of From
// into any of To, other than a language into itself.
type Languages struct {
	// Languages translated from, as tags without a region: `fr`, `pt`.
	From []string `json:"from"`
	// Languages translated into, the same way.
	To []string `json:"to"`
}

// Has is whether from may be translated into to.
func (l Languages) Has(from, to string) bool {
	return slices.Contains(l.From, Base(from)) && slices.Contains(l.To, Base(to))
}

// Why a provider did not translate. On any of them the next is tried.
var (
	// ErrPair: it does not have the pair of languages.
	ErrPair = errors.New("the pair of languages is not offered")
	// ErrQuota: what it may translate, in a month or a day, is used up.
	ErrQuota = errors.New("the quota is used up")
	// ErrBusy: too many requests lately.
	ErrBusy = errors.New("too many requests")
	// ErrDown: it cannot be reached, or answered with an error.
	ErrDown = errors.New("the provider is down")
)

// Base is a language tag without its region: "pt-BR" is "pt".
func Base(tag string) string {
	base, _, _ := strings.Cut(strings.ToLower(tag), "-")
	return base
}

// Chain is the providers in the order they are tried.
type Chain struct {
	providers []Provider

	mu    sync.Mutex
	known map[string]keptLanguages
}

// How long what a provider offers is kept, and how long before asking again
// one that could not answer.
const (
	languagesKept  = 24 * time.Hour
	languagesRetry = time.Minute
)

type keptLanguages struct {
	languages Languages
	until     time.Time
	ok        bool
}

func NewChain(providers ...Provider) *Chain {
	return &Chain{providers: providers, known: map[string]keptLanguages{}}
}

// Names are the providers' names, in order.
func (c *Chain) Names() []string {
	names := make([]string, 0, len(c.providers))
	for _, p := range c.providers {
		names = append(names, p.Name())
	}
	return names
}

// languagesOf is what a provider offers, asked once a day.
func (c *Chain) languagesOf(ctx context.Context, p Provider) (Languages, bool) {
	c.mu.Lock()
	kept, found := c.known[p.Name()]
	c.mu.Unlock()
	if found && time.Now().Before(kept.until) {
		return kept.languages, kept.ok
	}

	languages, err := p.Languages(ctx)
	kept = keptLanguages{languages: languages, ok: err == nil, until: time.Now().Add(languagesKept)}
	if err != nil {
		log.Printf("translation: %s could not say which languages it has: %v", p.Name(), err)
		kept.until = time.Now().Add(languagesRetry)
	}

	c.mu.Lock()
	c.known[p.Name()] = kept
	c.mu.Unlock()
	return kept.languages, kept.ok
}

// Languages are those of every provider together. A post open to everybody
// may be translated by any of them, so a client offers Translate for these.
func (c *Chain) Languages(ctx context.Context) Languages {
	var all Languages
	for _, p := range c.providers {
		languages, ok := c.languagesOf(ctx, p)
		if !ok {
			continue
		}
		all.From = union(all.From, languages.From)
		all.To = union(all.To, languages.To)
	}
	slices.Sort(all.From)
	slices.Sort(all.To)
	return all
}

// LocalLanguages is what the providers that run on this server may
// translate, together: a private message, or anything not open to
// everybody, goes to them alone.
func (c *Chain) LocalLanguages(ctx context.Context) Languages {
	var all Languages
	for _, p := range c.providers {
		if !p.Local() {
			continue
		}
		languages, ok := c.languagesOf(ctx, p)
		if !ok {
			continue
		}
		all.From = union(all.From, languages.From)
		all.To = union(all.To, languages.To)
	}
	slices.Sort(all.From)
	slices.Sort(all.To)
	return all
}

// Translated is a chain's answer: the translations, and which provider made
// them.
type Translated struct {
	Texts    []string
	Provider string
}

// Translate tries each provider in turn: one that does not have the pair is
// passed over, and so is one that is not Local where the post is not open to
// everybody. It answers ErrPair when none could have, and ErrDown when those
// that could all failed.
func (c *Chain) Translate(ctx context.Context, texts []string, from, to string, open bool) (Translated, error) {
	tried := false
	for _, p := range c.providers {
		if !open && !p.Local() {
			continue
		}
		languages, ok := c.languagesOf(ctx, p)
		if !ok {
			tried = true
			continue
		}
		if !languages.Has(from, to) {
			continue
		}

		tried = true
		out, err := p.Translate(ctx, texts, from, to)
		if err == nil && len(out) != len(texts) {
			err = fmt.Errorf("%w: %d translations for %d texts", ErrDown, len(out), len(texts))
		}
		if err != nil {
			log.Printf("translation: %s, %s to %s: %v", p.Name(), from, to, err)
			continue
		}
		return Translated{Texts: out, Provider: p.Name()}, nil
	}

	if !tried {
		return Translated{}, ErrPair
	}
	return Translated{}, ErrDown
}

func union(a, b []string) []string {
	for _, s := range b {
		if !slices.Contains(a, s) {
			a = append(a, s)
		}
	}
	return a
}
