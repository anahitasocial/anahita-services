package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"translation/pieces"
	"translation/providers"

	libs_constants "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/language"
	"anahita-libs/permissions"
	"anahita-libs/posts"
	"anahita-libs/ratelimit"
	libs_responses "anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

// Translating a post (roadmap row 62 of anahita-web, plans/translation.md):
// its words, an article's or a topic's title, and its pictures'
// descriptions, into the reader's language, by the first provider that can.
// A translation is made once for everybody who reads the post, and kept.

type translationsHandler struct {
	*Env
}

// How many posts one person may have translated in a minute. One kept
// already is not counted.
var translateLimit = ratelimit.Limit{Max: 20, Window: time.Minute}

// How long a translation is kept after it is made. A post that is changed is
// translated again, for its time of change is in the key.
const kept = 30 * 24 * time.Hour

// The version of what is kept: a change of the answer's fields is a new
// one, so that nothing kept in the old form is sent.
const keptVersion = 2

// titled are the kinds of post whose name is a title somebody wrote. A
// note's or a photo's is not shown.
var titled = map[string]bool{
	libs_constants.NodeMediumArticleEntityType: true,
	posts.TopicType: true,
	libs_constants.NodeMediumCollectionEntityType: true,
	libs_constants.NodeMediumTimelineEntityType:   true,
}

// TranslateRequest asks for a post in a language.
type TranslateRequest struct {
	// The post: a note, an article, a topic, a photo, a reply, from here or
	// from another server.
	PostID int64 `json:"post_id" validate:"required,min=1"`
	// The language wanted, as a language tag: `en`, `fr-CA`, `pt-BR`. The
	// web app asks in its own language.
	Language string `json:"language" validate:"required,max=12"`
}

// Translation is a post in another language. A field the post does not
// have is left out.
type Translation struct {
	// The post translated.
	PostID int64 `json:"post_id"`
	// The language it is in now, as it was asked for.
	Language string `json:"language"`
	// The language the post is written in, as its author said, or as
	// detected where they did not.
	From string `json:"from"`
	// What translated it: `bergamot` or `deepl`, to be said under it.
	Provider string `json:"provider"`
	// The title of an article, a topic, a collection or a timeline.
	Title string `json:"title,omitempty"`
	// The post's words, in Markdown as the post's own are.
	Content string `json:"content,omitempty"`
	// A photo's descriptions of its pictures, by their place in it.
	AltTexts []AltText `json:"alt_texts,omitempty"`
}

// AltText is one picture's description.
type AltText struct {
	// Its place in the post, from 0.
	Position int `json:"position"`
	// What the picture shows, in the language asked for.
	AltText string `json:"alt_text"`
}

// Translate answers with a post in the language asked for.
func (h *translationsHandler) Translate(c echo.Context) error {
	viewer, status := whoAsks(c)
	if status != 0 {
		return c.NoContent(status)
	}
	req := &TranslateRequest{}
	if err := c.Bind(req); err != nil || c.Validate(req) != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	to, ok := language.Normalize(req.Language)
	if !ok || to == language.Undetermined {
		return refuse(c, http.StatusBadRequest, "language_invalid", "The language is not a language tag.")
	}

	// A post the reader may not read is one there is none of.
	if !permissions.CanReadByID(h.Srv.GraphNodeGRPC, req.PostID, viewer) {
		return c.NoContent(http.StatusNotFound)
	}
	post, err := h.Srv.GraphNodeGRPC.Read(req.PostID)
	if err != nil || post == nil || !strings.HasPrefix(post.Type, libs_constants.NodeMediumPrefixEntityType) {
		return c.NoContent(http.StatusNotFound)
	}

	from, refused := h.fromTo(c, post, to)
	if refused != nil {
		return refused()
	}

	key := fmt.Sprintf("translation:%d:%d:%d:%s", keptVersion, post.ID, post.UpdatedAt.Unix(), to)
	translation := &Translation{}
	if h.found(key, translation) {
		return c.JSON(http.StatusOK, translation)
	}
	if ratelimit.Exceeded(h.Limiter, "translate", fmt.Sprint(viewer.ID), translateLimit) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	translation, err = h.translate(c, post, from, to)
	if err != nil {
		return failed(c, err)
	}
	h.keep(key, translation)
	return c.JSON(http.StatusOK, translation)
}

// whoAsks is who asks, or what to answer them: 401 for nobody signed in,
// 403 for a token that may not read posts and profiles.
func whoAsks(c echo.Context) (*entities.Viewer, int) {
	viewer := getViewer(c)
	if viewer == nil || !viewer.Authenticated || viewer.ID <= 0 {
		return nil, http.StatusUnauthorized
	}
	if !viewer.HasScope(libs_constants.OAuthScopeMediaRead) {
		return nil, http.StatusForbidden
	}
	return viewer, 0
}

// fromTo is the language a post's or a profile's words are in, or the
// refusal to send: none known, or the one asked for.
func (h *translationsHandler) fromTo(c echo.Context, node *entities.AnahitaNode, to string) (string, func() error) {
	from := h.languageOf(c.Request().Context(), node)
	if from == "" {
		return "", func() error {
			return refuse(c, http.StatusUnprocessableEntity, "language_unknown",
				"Which language it is in is not known.")
		}
	}
	if providers.Base(from) == providers.Base(to) {
		return "", func() error {
			return refuse(c, http.StatusUnprocessableEntity, "same_language",
				"It is in that language already.")
		}
	}
	return from, nil
}

// failed is the answer to a translation that could not be made.
func failed(c echo.Context, err error) error {
	if errors.Is(err, providers.ErrPair) {
		return refuse(c, http.StatusUnprocessableEntity, "pair_unsupported",
			"No translator here can translate it into that language.")
	}
	return refuse(c, http.StatusServiceUnavailable, "unavailable",
		"Translation is not available now. Try again later.")
}

// found reads a translation kept under key into into, if there is one.
func (h *translationsHandler) found(key string, into any) bool {
	kept, ok, _ := h.Cache.Get(key)
	return ok && json.Unmarshal([]byte(kept), into) == nil
}

// keep keeps a translation made, for whoever asks next.
func (h *translationsHandler) keep(key string, translation any) {
	stored, err := json.Marshal(translation)
	if err != nil {
		return
	}
	if err := h.Cache.Set(key, string(stored), kept); err != nil {
		log.Println("translation: could not keep a translation:", err)
	}
}

// languageOf is the language a node's words are in (plans/
// profile-translation.md): a post's, the one its author gave it, and else
// the one detected; a profile's, the one detected, and else its owner's
// own, for they may write about themselves in another. "" where neither is
// known. What is detected is kept as long as a translation, by the node and
// when it was last changed.
func (h *translationsHandler) languageOf(ctx context.Context, node *entities.AnahitaNode) string {
	own := node.Language
	if own == language.Undetermined {
		own = ""
	}
	profile := strings.HasPrefix(node.Type, libs_constants.NodeActorPrefixEntityType)
	if !profile && own != "" {
		return own
	}

	key := fmt.Sprintf("translation:language:%d:%d:%d", keptVersion, node.ID, node.UpdatedAt.Unix())
	detected, ok, _ := h.Cache.Get(key)
	if !ok {
		among := h.Translator.Languages(ctx).From
		detected = h.Detector.Language(wordsOf(node), among)
		// Kept only when there was something to choose from: a provider
		// whose catalogue could not be read says no languages for now.
		if len(among) > 1 {
			stored := detected
			if stored == "" {
				stored = language.Undetermined
			}
			if err := h.Cache.Set(key, stored, kept); err != nil {
				log.Println("translation: could not keep a language:", err)
			}
		}
	}
	if detected != "" && detected != language.Undetermined {
		return detected
	}
	return own
}

// wordsOf is what a node's language is told from: its words as a translator
// is given them, with what is set aside (addresses, mentions, hashtags)
// marked, and a title somebody wrote.
func wordsOf(node *entities.AnahitaNode) []string {
	var texts []string
	if titled[node.Type] {
		texts = append(texts, pieces.Plain(node.Name).Texts...)
	}
	return append(texts, pieces.Markdown(node.Body).Texts...)
}

// translate sends every field of the post in one call.
func (h *translationsHandler) translate(c echo.Context, post *entities.AnahitaNode, from, to string) (*Translation, error) {
	name := pieces.Plain("")
	if titled[post.Type] {
		name = pieces.Plain(post.Name)
	}
	body := pieces.Markdown(post.Body)

	var alts []*pieces.Doc
	var positions []int
	if post.Type == libs_constants.NodeMediumPhotoEntityType {
		files, err := h.Srv.MediaGRPC.BrowsePhotoFiles([]int64{post.ID})
		if err != nil {
			log.Println("translation: could not read the pictures' descriptions:", err)
		}
		for _, file := range files {
			if strings.TrimSpace(file.AltText) == "" {
				continue
			}
			alts = append(alts, pieces.Plain(file.AltText))
			positions = append(positions, file.Position)
		}
	}

	docs := append([]*pieces.Doc{name, body}, alts...)
	var texts []string
	for _, d := range docs {
		texts = append(texts, d.Texts...)
	}

	translation := &Translation{PostID: post.ID, Language: to, From: from}
	if len(texts) == 0 {
		// Nothing in it is words: a link alone, a mention alone.
		return nil, providers.ErrPair
	}

	translated, err := h.Translator.Translate(c.Request().Context(), texts, from, to, h.openToEverybody(post.ID))
	if err != nil {
		return nil, err
	}
	translation.Provider = translated.Provider

	rebuilt := make([]string, len(docs))
	at := 0
	for i, d := range docs {
		rebuilt[i] = d.Rebuild(translated.Texts[at : at+len(d.Texts)])
		at += len(d.Texts)
	}

	translation.Title = rebuilt[0]
	translation.Content = rebuilt[1]
	for i := range alts {
		translation.AltTexts = append(translation.AltTexts, AltText{Position: positions[i], AltText: rebuilt[2+i]})
	}
	return translation, nil
}

// openToEverybody is whether somebody who is not signed in may read the
// post: only then may it go to a provider the server does not run itself
// (Provider.Local). Asked of the graph as the reader's own reading is, with
// nobody signed in; on a members-only server, never.
func (h *translationsHandler) openToEverybody(id int64) bool {
	if h.MembersOnly {
		return false
	}
	return permissions.CanReadByID(h.Srv.GraphNodeGRPC, id, entities.NewViewer())
}

// Languages answers with what may be translated here: from any of From into
// any of To. A client offers Translate under a post in one of From, for a
// reader whose language is one of To and not the post's.
func (h *translationsHandler) Languages(c echo.Context) error {
	viewer := getViewer(c)
	if viewer == nil || !viewer.Authenticated || viewer.ID <= 0 {
		return c.NoContent(http.StatusUnauthorized)
	}
	ctx := c.Request().Context()
	all := h.Translator.Languages(ctx)
	return c.JSON(http.StatusOK, LanguagesAnswer{From: all.From, To: all.To, Private: h.Translator.LocalLanguages(ctx)})
}

// LanguagesAnswer is what may be translated here.
type LanguagesAnswer struct {
	// Any of these into any of To, but a language into itself.
	From []string `json:"from"`
	To   []string `json:"to"`
	// What a provider that runs on this server translates: a message is
	// translated only by one, and a client offers Translate under a
	// message by these.
	Private providers.Languages `json:"private"`
}

func refuse(c echo.Context, status int, code, description string) error {
	return c.JSON(status, libs_responses.Refusal{Error: code, Description: description})
}
