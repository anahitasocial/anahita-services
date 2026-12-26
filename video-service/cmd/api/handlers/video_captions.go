package handlers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	an_handlers "anahita-libs/handlers"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/responses"
	"anahita-libs/videos"
	"video/data/repositories"
	"video/encode"

	"github.com/labstack/echo/v4"
)

// Caption files added to a video in the composer (roadmap row 231 of
// anahita-web): made elsewhere, in a video editor or a captioning tool,
// and only shown here. Each is sent while the video is, with its
// language; checked, made WebVTT, and kept beside the upload until the
// worker keeps it with the video, in place of a track of the same
// language the file carries.
//
//	POST /videos/uploads/:id/captions   multipart, the file as "file", its language as "lang"

// Why a caption file is refused.
const (
	// Larger than the networks the post goes to take, with `max_bytes`.
	ErrCaptionsTooLarge = "captions_too_large"
	// Neither WebVTT nor SRT.
	ErrNotCaptions = "not_captions"
	// With no language, or one that is none.
	ErrCaptionLanguage = "caption_language"
	// Twenty already, Bluesky's limit, in every case.
	ErrTooManyCaptions = "too_many_captions"
)

// CaptionsWhy is those refusals in the API reference's words.
const CaptionsWhy = "`captions_too_large`, with `max_bytes`: larger than the post may have, 20,000 bytes " +
	"where it goes to Bluesky, 1 MB where it does not; `not_captions`: neither WebVTT nor SRT; " +
	"`caption_language`: no language; `too_many_captions`: twenty already"

// CaptionsEditWhy is those refusals when the files are changed after
// posting, held to 1 MB whatever networks the post went to.
const CaptionsEditWhy = "`captions_too_large`, with `max_bytes`: larger than 1 MB; " +
	"`not_captions`: neither WebVTT nor SRT; `caption_language`: no language; " +
	"`too_many_captions`: more than twenty"

// captionLimits says how large a caption file of a profile's videos may
// be where they go to its networks: posts.Limits, or a stand-in.
type captionLimits interface {
	CaptionMax(ctx context.Context, profileID int64) int64
}

// UploadCaptions takes a caption file for a video being sent.
func (h *videoHandler) UploadCaptions(c echo.Context) error {
	upload, refused := h.ownUpload(c)
	if refused != 0 {
		return c.NoContent(refused)
	}
	if upload.Kind != videos.KindVideo {
		return refuseUpload(c, http.StatusConflict, "not_a_video")
	}
	if upload.Status != videos.StatusUploading {
		return refuseUpload(c, http.StatusConflict, "not_uploading")
	}

	lang := videos.CaptionLang(c.FormValue("lang"))
	if lang == "" {
		return refuseUpload(c, http.StatusUnprocessableEntity, ErrCaptionLanguage)
	}
	field, err := c.FormFile("file")
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	maxBytes := h.captionMax(c.Request().Context(), upload)
	tooLarge := func() error {
		return c.JSON(http.StatusUnprocessableEntity, UploadTooLarge{Error: ErrCaptionsTooLarge, MaxBytes: maxBytes})
	}
	// What is read is no larger than is ever kept; what is kept, made
	// WebVTT, no larger than this post may have.
	if field.Size > videos.CaptionMaxBytes {
		return tooLarge()
	}
	file, err := field.Open()
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	defer file.Close()
	given, err := io.ReadAll(io.LimitReader(file, videos.CaptionMaxBytes+1))
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	if int64(len(given)) > videos.CaptionMaxBytes {
		return tooLarge()
	}
	vtt, err := encode.WebVTT(given)
	if err != nil {
		return refuseUpload(c, http.StatusUnprocessableEntity, ErrNotCaptions)
	}
	if int64(len(vtt)) > maxBytes {
		return tooLarge()
	}

	kept, ok := videos.WithGivenCaption(videos.GivenCaptions(upload.Captions), videos.GivenCaption{
		Lang:  lang,
		Key:   videos.GivenCaptionKey(videos.Folder(upload.OwnerID, upload.ID), lang),
		Bytes: int64(len(vtt)),
	})
	if !ok {
		return refuseUpload(c, http.StatusUnprocessableEntity, ErrTooManyCaptions)
	}
	if err := h.putGiven(c.Request().Context(), upload.ID, kept[len(kept)-1].Key, videos.MimeCaptions, vtt); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if err := h.Srv.Uploads.EditCaptions(upload.ID, videos.KeptGivenCaptions(kept)); err != nil {
		if errors.Is(err, repositories.ErrNotInState) {
			return refuseUpload(c, http.StatusConflict, "not_uploading")
		}
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.NoContent(http.StatusNoContent)
}

// captionMax is how large a caption file of the upload's video may be:
// the smallest limit of the networks its post goes to (the user,
// 2026-12-23). Bluesky's where it goes there: a post open to everybody on
// its writer's own profile, a channel's on the channel's, or a reply,
// which goes where its thread does; 1 MB where it goes nowhere that takes
// less, as a private post, one on a group's page or in the media library.
func (h *videoHandler) captionMax(ctx context.Context, upload *repositories.Upload) int64 {
	limit := int64(videos.CaptionMaxBytes)
	reply := upload.ParentID > 0 || upload.AfterUploadID != ""
	if upload.LibraryOnly || (!reply && upload.Access != constants.AnahitaAccessPublic) {
		return limit
	}
	limits, ok := h.Limits.(captionLimits)
	if !ok || limits == nil {
		return limit
	}
	writing := &entities.AnahitaNode{OwnerID: upload.OwnerID, CreatedBy: upload.PersonID, ParentID: upload.ParentID}
	if reply && writing.ParentID == 0 {
		// Answering the thread before it, once that is made.
		writing.ParentID = -1
	}
	if !reply && upload.OwnerID != upload.PersonID {
		// A channel's post is the channel's own; one on a group or an
		// event goes to no network of the writer's.
		owner, err := h.Srv.ActorsGRPC.Read(upload.OwnerID, entities.NewViewer())
		if err != nil || owner == nil {
			return limit
		}
		writing.OwnerType = owner.Type
		an_handlers.OwnPost(writing, upload.PersonID)
	}
	profileID := an_handlers.LimitedBy(writing)
	if profileID <= 0 {
		return limit
	}
	if network := limits.CaptionMax(ctx, profileID); network > 0 && network < limit {
		return network
	}
	return limit
}

// putGiven puts what was sent with an upload in storage, beside it, for
// the worker.
func (h *videoHandler) putGiven(ctx context.Context, uploadID, key, kind string, body []byte) error {
	address, err := h.Srv.Transfers.UploadURL(key, kind)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, address, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("Content-Type", kind)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		return errors.New("upload " + uploadID + ": storage answered " + res.Status)
	}
	return nil
}

// A posted video's caption files changed by whoever may edit it (roadmap
// row 231 of anahita-web), as PeerTube allows: the tracks to keep, and
// new files with their languages, in one go, so that the post is edited,
// and other servers told, once.
//
//	PUT /videos/:id/captions   multipart: "keep", the numbers of the tracks
//	                           kept, from 1, each once; "file" and "lang",
//	                           as many of one as of the other
//
// The copy on Bluesky keeps the captions it was posted with, since Bluesky
// changes nothing of a video after it is posted; so a file added here is
// held to the installation's 1 MB, whatever networks the post went to.

// CaptionsEditRequest names the post. What it takes is read from the form.
type CaptionsEditRequest struct {
	// The post's id.
	ID int64 `param:"id" validate:"required,numeric"`
}

// EditCaptions changes a posted video's caption files.
func (h *videoHandler) EditCaptions(c echo.Context) error {
	var (
		req    = &CaptionsEditRequest{}
		viewer = getViewer(c)
	)
	if err := c.Bind(req); err != nil || req.ID <= 0 {
		return c.NoContent(http.StatusBadRequest)
	}

	medium, err := h.Srv.MediaGRPC.Read(req.ID, viewer)
	if err != nil || medium == nil || !videos.IsOurs(medium.Type) {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	video := videos.FromMeta(medium.Meta)
	folder := videos.FolderOf(video)
	if video == nil || video.Loop || folder == "" {
		// A sound, or a GIF made a clip: no words to show.
		return refuseUpload(c, http.StatusConflict, "not_a_video")
	}
	mediumAccessCtx, err := h.getMediumAccessContext(medium, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.mayEdit(c, medium, viewer, mediumAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	form, err := c.MultipartForm()
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	keep, ok := keptNumbers(form.Value["keep"], len(video.Captions))
	files, langs := form.File["file"], form.Value["lang"]
	if !ok || len(files) != len(langs) {
		return c.NoContent(http.StatusBadRequest)
	}

	// Every file read and checked before any is kept.
	type added struct {
		lang string
		vtt  []byte
	}
	adding := make([]added, 0, len(files))
	for i, field := range files {
		lang := videos.CaptionLang(langs[i])
		if lang == "" {
			return refuseUpload(c, http.StatusUnprocessableEntity, ErrCaptionLanguage)
		}
		if field.Size > videos.CaptionMaxBytes {
			return c.JSON(http.StatusUnprocessableEntity, UploadTooLarge{Error: ErrCaptionsTooLarge, MaxBytes: videos.CaptionMaxBytes})
		}
		file, err := field.Open()
		if err != nil {
			return c.NoContent(http.StatusBadRequest)
		}
		given, err := io.ReadAll(io.LimitReader(file, videos.CaptionMaxBytes+1))
		file.Close()
		if err != nil {
			return c.NoContent(http.StatusBadRequest)
		}
		vtt, err := encode.WebVTT(given)
		if err != nil {
			return refuseUpload(c, http.StatusUnprocessableEntity, ErrNotCaptions)
		}
		if len(given) > videos.CaptionMaxBytes || len(vtt) > videos.CaptionMaxBytes {
			return c.JSON(http.StatusUnprocessableEntity, UploadTooLarge{Error: ErrCaptionsTooLarge, MaxBytes: videos.CaptionMaxBytes})
		}
		adding = append(adding, added{lang: lang, vtt: vtt})
	}

	captions := make([]videos.Caption, 0, len(keep)+len(adding))
	for _, n := range keep {
		captions = append(captions, video.Captions[n-1])
	}
	stored := []string{}
	// Never a file a track had, has, or was just given.
	taken := append([]videos.Caption{}, video.Captions...)
	for _, each := range adding {
		key := videos.NewCaptionsKey(folder, taken)
		taken = append(taken, videos.Caption{Key: key})
		kept := videos.Caption{Lang: each.lang, Key: key, Bytes: int64(len(each.vtt))}
		n := videos.WithCaption(captions, each.lang)
		if n == 0 {
			h.deleteStored(stored)
			return refuseUpload(c, http.StatusUnprocessableEntity, ErrTooManyCaptions)
		}
		if err := h.putGiven(c.Request().Context(), fmt.Sprint(medium.ID), key, videos.MimeCaptions, each.vtt); err != nil {
			log.Println(err)
			h.deleteStored(stored)
			return c.NoContent(http.StatusInternalServerError)
		}
		stored = append(stored, key)
		if n <= len(captions) {
			captions[n-1] = kept
		} else {
			captions = append(captions, kept)
		}
	}

	// What is no longer one of its tracks is let go once the post says so.
	inUse := map[string]bool{}
	for _, each := range captions {
		inUse[each.Key] = true
	}
	gone := []string{}
	for _, each := range video.Captions {
		if !inUse[each.Key] {
			gone = append(gone, each.Key)
		}
	}

	video.Captions = captions
	meta, err := videos.IntoMeta(medium.Meta, video)
	if err != nil {
		h.deleteStored(stored)
		return c.NoContent(http.StatusInternalServerError)
	}
	medium.Meta = meta
	medium.ModifiedBy = viewer.ID
	medium, err = h.Srv.MediaGRPC.Edit(medium, viewer)
	if err != nil {
		log.Println(err)
		h.deleteStored(stored)
		return c.NoContent(http.StatusNotFound)
	}
	h.deleteStored(gone)

	if err = h.onAfterFetched(c, medium); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	batchPresignPaths(h.Env, []*entities.AnahitaNode{medium})
	resp := (&responses.MediumNodeResponse{}).MapMediumNode(medium)
	return c.JSON(http.StatusOK, resp)
}

// keptNumbers reads the tracks to keep: each a number from 1 to `count`,
// once, in the order given.
func keptNumbers(given []string, count int) ([]int, bool) {
	seen := map[int]bool{}
	keep := make([]int, 0, len(given))
	for _, each := range given {
		n, err := strconv.Atoi(strings.TrimSpace(each))
		if err != nil || n < 1 || n > count || seen[n] {
			return nil, false
		}
		seen[n] = true
		keep = append(keep, n)
	}
	return keep, true
}
