package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	an_entities "anahita-libs/data/entities"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"anahita-libs/responses"
	"anahita-libs/servicecalls"
	"message/constants"

	"github.com/labstack/echo/v4"
)

// Translating messages (roadmap row 254 of anahita-web,
// plans/message-translation.md): people who write in different languages
// read each other in their own. message-service alone opens a message: it
// checks that the reader may read it, and sends its words to
// translation-service, which has them translated by a provider the server
// runs itself, never DeepL. Nothing of a translation is kept.

// Translator is translation-service, over servicecalls: the client, or a
// test's.
type Translator interface {
	Translate(ctx context.Context, host string, asked servicecalls.TextToTranslate) (servicecalls.TranslatedText, error)
	Languages(ctx context.Context, host string, texts []string) ([]string, error)
}

// How many messages one person may have translated in a minute, as many as
// posts.
var translateLimit = ratelimit.Limit{Max: 20, Window: time.Minute}

// MessageTranslateRequest asks for a message in a language.
type MessageTranslateRequest struct {
	ID        int64 `param:"id" validate:"required,numeric,min=1"`
	MessageID int64 `param:"message_id" validate:"required,numeric,min=1"`
	// The language wanted, as a language tag: `en`, `fr-CA`. The web app
	// asks in its own language.
	Language string `json:"language" validate:"required,max=12"`
}

// MessageTranslation is a message's words in another language.
type MessageTranslation struct {
	MessageID int64 `json:"message_id"`
	// The language it is in now, as it was asked for.
	Language string `json:"language"`
	// The language it was written in, as detected.
	From string `json:"from"`
	// What translated it: `bergamot`.
	Provider string `json:"provider"`
	// Its words, translated; a mention, a hashtag and a link's address as
	// they were.
	Text string `json:"text"`
}

// Translate answers with a message's words in the language asked for.
func (h *MessageHandler) Translate(c echo.Context) error {
	viewer := getViewer(c)
	req := &MessageTranslateRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	m, status := h.reactable(ctx, chat, req.MessageID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	opened := h.open(chat, m)
	if opened == nil {
		return c.NoContent(http.StatusInternalServerError)
	}
	if strings.TrimSpace(opened.Text) == "" || h.Translator == nil {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{Error: "pair_unsupported",
			Description: "There is nothing in it to translate, or nothing here translates."})
	}
	if h.limited(constants.RateLimitTranslations, viewer, translateLimit) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	from, _ := h.languages.get(m.ID)
	translated, err := h.Translator.Translate(ctx, h.Config.TranslationHost, servicecalls.TextToTranslate{
		Text: opened.Text,
		From: from,
		To:   req.Language,
	})
	var refused *servicecalls.TranslationRefused
	switch {
	case errors.As(err, &refused):
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{Error: refused.Code,
			Description: refusals[refused.Code]})
	case err != nil:
		log.Println("message translation:", err)
		return c.JSON(http.StatusServiceUnavailable, responses.Refusal{Error: "unavailable",
			Description: "Translation is not available now. Try again later."})
	}
	return c.JSON(http.StatusOK, MessageTranslation{
		MessageID: m.ID,
		Language:  req.Language,
		From:      translated.From,
		Provider:  translated.Provider,
		Text:      translated.Text,
	})
}

// refusals say what translation-service's codes mean.
var refusals = map[string]string{
	"language_unknown": "Which language it is in cannot be told.",
	"same_language":    "It is in that language already.",
	"pair_unsupported": "No translator here can translate it into that language.",
}

// addLanguages says the language of each message somebody else wrote, as
// translation-service detects it, for an app to offer Translate under one
// in another language than the reader's. Each message's is asked once,
// and kept in memory alone: a message's words never change. When
// translation-service does not answer, it is asked again a minute later,
// and the messages say none meanwhile.
func (env *Env) addLanguages(ctx context.Context, viewer *an_entities.Viewer, data []*MessageResponse) {
	if env.Translator == nil {
		return
	}
	var ask []*MessageResponse
	for _, m := range data {
		if m.AuthorID == viewer.ID || strings.TrimSpace(m.Text) == "" {
			continue
		}
		if language, ok := env.languages.get(m.ID); ok {
			m.Language = language
			continue
		}
		ask = append(ask, m)
	}
	if len(ask) == 0 || !env.languages.mayAsk() {
		return
	}
	if len(ask) > servicecalls.MostToTell {
		ask = ask[:servicecalls.MostToTell]
	}
	texts := make([]string, len(ask))
	for i, m := range ask {
		texts[i] = m.Text
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	told, err := env.Translator.Languages(ctx, env.Config.TranslationHost, texts)
	if err != nil {
		env.languages.failed()
		return
	}
	for i, m := range ask {
		env.languages.put(m.ID, told[i])
		m.Language = told[i]
	}
}

// languageMemory is each message's language, by its id, as it was told:
// "" where it could not be. Forgotten all at once when it holds mostKnown.
type languageMemory struct {
	mu     sync.Mutex
	known  map[int64]string
	asleep time.Time
}

const (
	mostKnown = 50000
	// How long translation-service is left alone when it does not answer.
	askAgain = time.Minute
)

func (l *languageMemory) get(id int64) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	language, ok := l.known[id]
	return language, ok
}

func (l *languageMemory) put(id int64, language string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.known == nil || len(l.known) >= mostKnown {
		l.known = map[int64]string{}
	}
	l.known[id] = language
}

func (l *languageMemory) mayAsk() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return time.Now().After(l.asleep)
}

func (l *languageMemory) failed() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asleep = time.Now().Add(askAgain)
}
