package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"unicode/utf8"

	"translation/pieces"
	"translation/providers"

	"anahita-libs/language"
	"anahita-libs/servicecalls"
)

// Translating messages (roadmap row 254 of anahita-web,
// plans/message-translation.md): message-service, which alone opens a
// chat's messages, asks here on servicecalls.Port, which the gateway never
// routes, once it has checked that the reader may read the message. A
// message is private: it goes only to a provider that runs on this server,
// never to DeepL, and nothing of it is kept, nor logged.

// InternalHandler answers what the installation's own services ask.
type InternalHandler struct {
	*Env
}

// mostText is the longest text taken: a message holds 1,000 characters.
const mostText = 4000

// Routes are message-service's.
func (h *InternalHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+servicecalls.TranslationsPath, h.translate)
	mux.HandleFunc("POST "+servicecalls.LanguagesPath, h.languages)
	return mux
}

// translate answers with a message's words in the language asked for.
func (h *InternalHandler) translate(w http.ResponseWriter, r *http.Request) {
	asked := servicecalls.TextToTranslate{}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&asked) != nil ||
		!utf8.ValidString(asked.Text) || len(asked.Text) > mostText {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	to, ok := language.Normalize(asked.To)
	if !ok || to == language.Undetermined {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	body := pieces.Markdown(asked.Text)

	from := asked.From
	if from == "" || from == language.Undetermined {
		from = h.Detector.Language(body.Texts, h.Translator.LocalLanguages(ctx).From)
	}
	switch {
	case from == "":
		servicecalls.Answer(w, http.StatusUnprocessableEntity, 0, "language_unknown")
		return
	case providers.Base(from) == providers.Base(to):
		servicecalls.Answer(w, http.StatusUnprocessableEntity, 0, "same_language")
		return
	case len(body.Texts) == 0:
		servicecalls.Answer(w, http.StatusUnprocessableEntity, 0, "pair_unsupported")
		return
	}

	translated, err := h.Translator.Translate(ctx, body.Texts, from, to, false)
	if errors.Is(err, providers.ErrPair) {
		servicecalls.Answer(w, http.StatusUnprocessableEntity, 0, "pair_unsupported")
		return
	}
	if err != nil {
		log.Println("translation: a message could not be translated")
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	servicecalls.AnswerJSON(w, servicecalls.TranslatedText{
		Text:     body.Rebuild(translated.Texts),
		From:     from,
		Provider: translated.Provider,
	})
}

// languages answers with the language of each text, among those a provider
// on this server translates from: "" where it cannot be told for sure.
func (h *InternalHandler) languages(w http.ResponseWriter, r *http.Request) {
	asked := servicecalls.TextsToTell{}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&asked) != nil ||
		len(asked.Texts) > servicecalls.MostToTell {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	among := h.Translator.LocalLanguages(r.Context()).From
	// Nothing here to translate with, or its languages not known yet: no
	// answer, so that none is taken for a message's.
	if len(among) < 2 {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	told := make([]string, len(asked.Texts))
	for i, text := range asked.Texts {
		if len(text) > mostText || !utf8.ValidString(text) {
			continue
		}
		if found := h.Detector.Language(pieces.Markdown(text).Texts, among); found != "" {
			told[i] = found
		}
	}
	servicecalls.AnswerJSON(w, servicecalls.ToldLanguages{Languages: told})
}
