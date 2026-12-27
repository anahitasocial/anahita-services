package handlers

import (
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
	// The language the post is written in, as its author said.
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
	viewer := getViewer(c)
	if viewer == nil || !viewer.Authenticated || viewer.ID <= 0 {
		return c.NoContent(http.StatusUnauthorized)
	}
	if !viewer.HasScope(libs_constants.OAuthScopeMediaRead) {
		return c.NoContent(http.StatusForbidden)
	}

	req := &TranslateRequest{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	if err := c.Validate(req); err != nil {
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

	from := post.Language
	if from == "" || from == language.Undetermined {
		return refuse(c, http.StatusUnprocessableEntity, "language_unknown",
			"The post does not say which language it is in.")
	}
	if providers.Base(from) == providers.Base(to) {
		return refuse(c, http.StatusUnprocessableEntity, "same_language",
			"The post is in that language already.")
	}

	key := fmt.Sprintf("translation:%d:%d:%d:%s", keptVersion, post.ID, post.UpdatedAt.Unix(), to)
	if found, ok, _ := h.Cache.Get(key); ok {
		translation := &Translation{}
		if json.Unmarshal([]byte(found), translation) == nil {
			return c.JSON(http.StatusOK, translation)
		}
	}

	if ratelimit.Exceeded(h.Limiter, "translate", fmt.Sprint(viewer.ID), translateLimit) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	translation, err := h.translate(c, post, from, to)
	switch {
	case errors.Is(err, providers.ErrPair):
		return refuse(c, http.StatusUnprocessableEntity, "pair_unsupported",
			"No translator here can translate this post into that language.")
	case err != nil:
		return refuse(c, http.StatusServiceUnavailable, "unavailable",
			"Translation is not available now. Try again later.")
	}

	if stored, err := json.Marshal(translation); err == nil {
		if err := h.Cache.Set(key, string(stored), kept); err != nil {
			log.Println("translation: could not keep a translation:", err)
		}
	}
	return c.JSON(http.StatusOK, translation)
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
	return c.JSON(http.StatusOK, h.Translator.Languages(c.Request().Context()))
}

func refuse(c echo.Context, status int, code, description string) error {
	return c.JSON(status, libs_responses.Refusal{Error: code, Description: description})
}
