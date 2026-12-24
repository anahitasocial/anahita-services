package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/permissions"
	"anahita-libs/videos"
	"log"
	"net/http"
	"strconv"

	"video/cards"
	"video/encode"

	"github.com/labstack/echo/v4"
)

// File sends whoever asks to one of a video's files: a size of it,
// "720.mp4", or its poster, "poster.jpg"; or an audio post's, "audio.m4a",
// "cover.jpg" and its listening card, "card.jpg" (roadmap row 184 of
// anahita-web), drawn here when it is not there yet; and an audio album's
// recordings, "audio-1.m4a" to "audio-20.m4a" (row 205), and their
// pictures, "cover-1.jpg" to "cover-20.jpg" (row 226).
//
// GET /videos/:id/files/:name
//
// A post says where its files are with addresses of this kind, which stay
// the same; each is answered with a redirect to a signed address in
// storage, good for a few minutes, where the file itself is read, in
// ranges, as a player asks for it. So a file is only ever reached by
// somebody who may see the post, asked each time, and never by an address
// that goes on working after the post is made private or removed.
func (h *videoHandler) File(c echo.Context) error {
	viewer := getViewer(c)

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.NoContent(http.StatusNotFound)
	}

	// Reading a post by its id asks nothing about who is reading. This does.
	if !permissions.CanReadByID(h.Srv.GraphNodeGRPC, id, viewer) {
		return c.NoContent(http.StatusNotFound)
	}

	medium, err := h.Srv.MediaGRPC.Read(id, viewer)
	// A video post, or a post from elsewhere whose video was copied here.
	if err != nil || medium == nil ||
		(!videos.IsOurs(medium.Type) && videos.ElsewhereFromMeta(medium.Meta) == nil) {
		return c.NoContent(http.StatusNotFound)
	}

	key := ""
	name := c.Param("name")
	// An audio post's one file and its cover (roadmap row 137).
	if audio := videos.AudioFromMeta(medium.Meta); audio != nil {
		switch name {
		case videos.AudioFile:
			key = audio.Key
		case videos.CoverFile:
			key = audio.Cover
		case videos.CardFile:
			key = h.card(c, medium, audio)
		case videos.PictureFile:
			// Square, for the fediverse's players: the cover, the
			// file's picture or the author's photo.
			author := medium.Author
			if author == nil || author.ID == 0 {
				author, _ = h.Srv.ActorsGRPC.Read(medium.CreatedBy, entities.NewViewer())
			}
			key = videos.CardSource(medium, author, audio)
		default:
			// One of an audio album's recordings, by its number from 1
			// (roadmap row 205 of anahita-web).
			if n, ok := videos.RecordingNumber(name); ok && n <= len(audio.Album) {
				key = audio.Album[n-1].Key
			}
			// And the picture its file carried (row 226).
			if n, ok := videos.RecordingCoverNumber(name); ok && n <= len(audio.Album) {
				key = audio.Album[n-1].Cover
			}
		}
	} else if video := videos.FromMeta(medium.Meta); video != nil {
		if _, ok := videos.CaptionsNumber(name); ok {
			caption, found := videos.CaptionByFile(video.Captions, name)
			if !found {
				return c.NoContent(http.StatusNotFound)
			}
			return h.captions(c, caption.Key)
		}
		if name == "poster.jpg" {
			key = video.Poster
		} else if height, ok := videos.FileHeight(name); ok {
			if rendition := video.Rendition(height); rendition != nil {
				key = rendition.Key
			}
		}
	}
	if key == "" {
		return c.NoContent(http.StatusNotFound)
	}

	req := services.NewFileRequest().Presign
	req.Path = key
	address, err := h.Srv.FilesGRPC.Presign(req)
	if err != nil || address == "" {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// Not kept by anything in between: who may see it is asked each time.
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.Redirect(http.StatusFound, address)
}

// captions answers with a track of a video's words itself, not a redirect
// to storage (roadmap row 231 of anahita-web): the web app reads it with
// its own request and gives it to the player as an address of the page's
// own, and a request of a script's that is sent on to storage, on another
// origin, would need a CORS rule there on every server. A track is small:
// a megabyte at most.
func (h *videoHandler) captions(c echo.Context, key string) error {
	req := services.NewFileRequest().Read
	req.Path = key
	file, err := h.Srv.FilesGRPC.Read(req)
	if err != nil || file == nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	c.Response().Header().Set("Cache-Control", "private, no-store")
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	return c.Blob(http.StatusOK, videos.MimeCaptions+"; charset=utf-8", file.Content)
}

// card is the key of an audio post's listening card, drawn first if it is
// not there: after its cover changed, or when the worker could not draw it.
// One drawn before from a picture it no longer has stays beside it, small,
// until the post is deleted and the file sweep removes them (graph-grpc's
// sweeper). Empty when there is none to send.
func (h *videoHandler) card(c echo.Context, medium *entities.AnahitaNode, audio *videos.Audio) string {
	author := medium.Author
	if author == nil || author.ID == 0 {
		author, _ = h.Srv.ActorsGRPC.Read(medium.CreatedBy, entities.NewViewer())
	}
	source := videos.CardSource(medium, author, audio)
	key := videos.CardKey(audio, source)
	if key == "" {
		return ""
	}

	exists := services.NewFileRequest().Exists
	exists.Path = key
	if there, err := h.Srv.FilesGRPC.Exists(exists); err == nil && there {
		return key
	}

	maker := cards.Maker{Transfers: h.Srv.Transfers, Draw: encode.Card}
	if err := maker.Make(c.Request().Context(), source, key, audio.Duration); err != nil {
		log.Printf("post %d: no listening card: %v", medium.ID, err)
		return ""
	}

	return key
}
