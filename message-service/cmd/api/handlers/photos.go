package handlers

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"anahita-libs/crypt"
	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/images"
	"anahita-libs/ratelimit"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
	"message/data/repositories"
	"message/seal"

	"github.com/labstack/echo/v4"
)

// Photos in messages (anahita-web roadmap row 250;
// plans/done/photos-in-messages.md). A photo is added to a chat first, made in
// a post's sizes, each sealed with the chat's key and stored; the message
// that sends it names it after. Nothing of it is ever in the store in the
// clear, and no address to the store is given out: message-service opens
// each size for somebody who may read its message, and sends it.

type PhotoHandler struct {
	*Env
}

// RefusedPhotos is a message whose photos cannot be sent: more than four,
// one that is not the writer's in that chat or was sent already, or a
// description too long; or photos in a chat on Bluesky, which takes none.
const RefusedPhotos = "photos"

func init() {
	refusedDescriptions[RefusedPhotos] = "a message has at most four photos, each added to its chat by the writer and not yet sent, " +
		"each description at most 1,500 characters; a chat on Bluesky takes none"
}

// PhotoAddRequest adds a photo to a chat, in the form's `photo` field.
type PhotoAddRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
}

// PhotoReadRequest is one size of a photo.
type PhotoReadRequest struct {
	ID      int64  `param:"id" validate:"required,numeric,min=1"`
	PhotoID int64  `param:"photo_id" validate:"required,numeric,min=1"`
	Size    string `param:"size" validate:"required,oneof=square small medium large xlarge xxlarge original"`
}

// photoPath is where one size of a photo is stored, sealed.
func photoPath(chatID int64, name, size string) string {
	return fmt.Sprintf(constants.PhotoFolder, chatID) + name + "_" + size + "." + constants.PhotoExtension
}

// photoURLs are the addresses of a photo's sizes, at message-service
// itself, which opens them for whoever may see them.
func (env *Env) photoURLs(p *entities.Photo) map[string]string {
	urls := map[string]string{}
	for _, size := range constants.PhotoSizes {
		urls[size.Name] = fmt.Sprintf("%s/messages/chats/%d/photos/%d/%s", env.API, p.ChatID, p.ID, size.Name)
	}
	return urls
}

func (env *Env) photoResponse(p *entities.Photo, description string) PhotoResponse {
	return PhotoResponse{ID: p.ID, Width: p.Width, Height: p.Height, Description: description, URLs: env.photoURLs(p)}
}

// deletePhotoFiles removes every size of a photo; one not there is no
// matter.
func (env *Env) deletePhotoFiles(p *entities.Photo) error {
	var failed error
	for _, size := range constants.PhotoSizes {
		del := libs_services.NewFileRequest().Delete
		del.Path = photoPath(p.ChatID, p.Name, size.Name)
		if err := env.Srv.FilesGRPC.Delete(del); err != nil {
			failed = err
		}
	}
	return failed
}

// Add takes a photo into a chat, for a message the viewer is about to
// send: checked by the rules a post's photo is, made in a post's sizes,
// each sealed with the chat's key and stored. Not on Bluesky, which takes
// none in a chat.
func (h *PhotoHandler) Add(c echo.Context) error {
	viewer := getViewer(c)
	req := &PhotoAddRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if onBluesky(chat) {
		return refuse(c, http.StatusConflict, RefusedPhotos)
	}
	if h.limited(constants.RateLimitPhotos, viewer, ratelimit.Limit{
		Max: constants.PhotosPerMinute, Window: constants.MessagesWindow}) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	header, err := c.FormFile("photo")
	if err != nil || header == nil {
		return refuse(c, http.StatusBadRequest, RefusedFileRequired)
	}
	opened, err := header.Open()
	if err != nil {
		return refuse(c, http.StatusBadRequest, RefusedFileUnreadable)
	}
	defer opened.Close()
	content, err := io.ReadAll(io.LimitReader(opened, constants.PhotoMaxBytes+1))
	if err != nil {
		return refuse(c, http.StatusBadRequest, RefusedFileUnreadable)
	}

	made, status, refused := makePhoto(content)
	if status != 0 {
		return refuse(c, status, refused)
	}

	p, status, refused := h.storePhoto(ctx, chat, viewer.ID, made)
	if status != 0 {
		return failed(c, status, refused)
	}
	return c.JSON(http.StatusCreated, h.photoResponse(p, ""))
}

// storePhoto keeps a photo made for a chat, not yet sent: its row, then
// each size sealed with the chat's key and stored. What was kept is taken
// away again if a later part fails. It answers the photo, or the status
// and refusal to answer with.
func (env *Env) storePhoto(ctx context.Context, chat *entities.Chat, addedBy int64, made *made) (*entities.Photo, int, string) {
	key, err := env.Keys.Key(chat)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError, ""
	}
	name, _, _ := strings.Cut(made.filename, ".")
	p := &entities.Photo{
		ChatID:   chat.ID,
		AddedBy:  addedBy,
		Name:     name,
		Mimetype: made.mimetype,
		Width:    made.width,
		Height:   made.height,
	}
	// Kept first, for its id is part of what each size is sealed to;
	// swept with whatever was stored if what follows fails.
	if _, err := env.Photos.Add(ctx, p); err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError, ""
	}
	undo := func() {
		_ = env.deletePhotoFiles(p)
		_ = env.Photos.Delete(context.Background(), p.ID)
	}
	for _, size := range constants.PhotoSizes {
		sealed, err := seal.SealPhoto(key, chat.ID, p.ID, size.Name, made.sizes[size.Name])
		if err != nil {
			log.Println(err)
			undo()
			return nil, http.StatusInternalServerError, ""
		}
		if len(sealed) > constants.PhotoMaxStored {
			undo()
			return nil, http.StatusRequestEntityTooLarge, RefusedFileTooLarge
		}
		add := libs_services.NewFileRequest().Add
		add.Path = photoPath(chat.ID, name, size.Name)
		add.Content = sealed
		add.Mimetype = "application/octet-stream"
		add.Size = int64(len(sealed))
		if _, err := env.Srv.FilesGRPC.Add(add); err != nil {
			log.Println(err)
			undo()
			return nil, http.StatusInternalServerError, ""
		}
	}
	return p, 0, ""
}

// made is a photo made in every size, in the clear, before it is sealed.
type made struct {
	filename string
	mimetype string
	width    int
	height   int
	sizes    map[string][]byte
}

// makePhoto checks a picture as a post's photo is checked
// (photo-service, storeImage), and makes each size from the largest.
// The camera's details are left behind, for every size is written again.
func makePhoto(content []byte) (*made, int, string) {
	content, mimetype, err := images.Accept(content, constants.PhotoMaxBytes, constants.PhotoMaxPixels)
	switch {
	case err == nil:
	case errors.Is(err, images.ErrUnsupported):
		return nil, http.StatusUnsupportedMediaType, RefusedFileUnsupported
	case errors.Is(err, images.ErrTooLarge):
		return nil, http.StatusRequestEntityTooLarge, RefusedFileTooLarge
	default:
		return nil, http.StatusBadRequest, RefusedFileUnreadable
	}
	// A PNG with nothing see-through kept as a JPEG, as a post's is.
	content, mimetype, err = images.AsPhoto(content, mimetype)
	if err != nil {
		return nil, http.StatusBadRequest, RefusedFileUnreadable
	}
	filename, err := images.GenerateUniqueFilename(mimetype)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError, ""
	}
	largest, err := images.FitLongest(content, constants.PhotoMaxSide)
	if err != nil {
		return nil, http.StatusBadRequest, RefusedFileUnreadable
	}
	width, height, err := images.Dimensions(largest)
	if err != nil {
		return nil, http.StatusBadRequest, RefusedFileUnreadable
	}
	m := &made{filename: filename, mimetype: mimetype, width: width, height: height, sizes: map[string][]byte{}}
	for _, size := range constants.PhotoSizes {
		var resized []byte
		switch {
		case size.Side == 0:
			resized = largest
		case size.Square:
			resized, err = images.SquareImage(largest, size.Side)
		default:
			resized, err = images.FitLongest(largest, size.Side)
		}
		if err != nil {
			return nil, http.StatusBadRequest, RefusedFileUnreadable
		}
		m.sizes[size.Name] = resized
	}
	return m, 0, ""
}

// Read sends one size of a photo, opened, to somebody who may read its
// message: in the chat, since they began to read it, not removed by them,
// and not by somebody they block. A photo not yet sent, to whoever added
// it alone.
func (h *PhotoHandler) Read(c echo.Context) error {
	viewer := getViewer(c)
	req := &PhotoReadRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	p, err := h.Photos.Read(ctx, req.PhotoID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && p.ChatID != chat.ID) {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if !h.maySee(ctx, chat, p, viewer) {
		return c.NoContent(http.StatusNotFound)
	}

	// The same photo and size never change: the browser keeps what it
	// was sent, for the reader alone.
	tag := fmt.Sprintf(`"%d-%s"`, p.ID, req.Size)
	c.Response().Header().Set("Cache-Control", "private, max-age=86400")
	c.Response().Header().Set("ETag", tag)
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	if c.Request().Header.Get("If-None-Match") == tag {
		return c.NoContent(http.StatusNotModified)
	}

	plain, err := h.openPhoto(chat, p, req.Size)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	return c.Blob(http.StatusOK, p.Mimetype, plain)
}

// openPhoto reads one size of a photo from the store, and opens it with
// its chat's key.
func (env *Env) openPhoto(chat *entities.Chat, p *entities.Photo, size string) ([]byte, error) {
	read := libs_services.NewFileRequest().Read
	read.Path = photoPath(chat.ID, p.Name, size)
	file, err := env.Srv.FilesGRPC.Read(read)
	if err != nil {
		return nil, fmt.Errorf("photo %d, %s: %w", p.ID, size, err)
	}
	key, err := env.Keys.Key(chat)
	if err != nil {
		return nil, err
	}
	return seal.OpenPhoto(key, chat.ID, p.ID, size, file.Content)
}

// maySee says whether the viewer may see a photo of a chat they are in.
func (env *Env) maySee(ctx context.Context, chat *entities.Chat, p *entities.Photo, viewer *an_entities.Viewer) bool {
	return env.mayRead(ctx, chat, p.MessageID, p.AddedBy, viewer)
}

// mayRead says whether the viewer may read what a message of a chat they
// are in holds, a photo or a voice note: as they may read the message, or,
// before it is sent (messageID 0), if they added it.
func (env *Env) mayRead(ctx context.Context, chat *entities.Chat, messageID, addedBy int64, viewer *an_entities.Viewer) bool {
	if messageID == 0 {
		return addedBy == viewer.ID
	}
	found, err := env.Chats.MessagesIn(ctx, viewer.ID, chat.ID, []int64{messageID})
	if err != nil {
		log.Println(err)
		return false
	}
	if len(found) != 1 || found[0].CreatedAt.Before(since(chat, viewer)) {
		return false
	}
	return !env.hidden(chat, viewer)[found[0].AuthorID]
}

// photosFor checks the photos a message is to send, and gives them as its
// body holds them: "" and the list, or a refusal.
func (env *Env) photosFor(ctx context.Context, chat *entities.Chat, viewer *an_entities.Viewer, asked []PhotoField) ([]entities.PhotoRef, string, error) {
	if len(asked) == 0 {
		return nil, "", nil
	}
	if len(asked) > constants.MaxPhotos || onBluesky(chat) {
		return nil, RefusedPhotos, nil
	}
	ids := []int64{}
	seen := map[int64]bool{}
	refs := []entities.PhotoRef{}
	for _, a := range asked {
		if a.ID <= 0 || seen[a.ID] || utf8.RuneCountInString(a.Description) > constants.MaxPhotoDescription {
			return nil, RefusedPhotos, nil
		}
		seen[a.ID] = true
		ids = append(ids, a.ID)
		refs = append(refs, entities.PhotoRef{ID: a.ID, Description: strings.TrimSpace(a.Description)})
	}
	found, err := env.Photos.Unsent(ctx, chat.ID, viewer.ID, ids)
	if err != nil {
		return nil, "", err
	}
	if len(found) != len(ids) {
		return nil, RefusedPhotos, nil
	}
	return refs, "", nil
}

// withPhotos puts in what a page of messages' photos are: their sizes in
// pixels and their addresses, beside what their message's body says of
// them. A photo no longer there is left out.
func (env *Env) withPhotos(ctx context.Context, chat *entities.Chat, data []*MessageResponse) {
	ids := []int64{}
	for _, r := range data {
		if len(r.Photos) > 0 {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	list, err := env.Photos.Of(ctx, chat.ID, ids)
	if err != nil {
		log.Println(err)
	}
	byID := map[int64]*entities.Photo{}
	for _, p := range list {
		byID[p.ID] = p
	}
	for _, r := range data {
		kept := []PhotoResponse{}
		for _, ref := range r.Photos {
			if p, ok := byID[ref.ID]; ok && p.MessageID == r.ID {
				kept = append(kept, env.photoResponse(p, ref.Description))
			}
		}
		if len(r.Photos) > 0 {
			r.Photos = kept
		}
	}
}

// photoRefs is what a message's body says of its photos, before
// withPhotos puts in the rest.
func photoRefs(body entities.Body) []PhotoResponse {
	if len(body.Photos) == 0 {
		return nil
	}
	list := make([]PhotoResponse, 0, len(body.Photos))
	for _, ref := range body.Photos {
		list = append(list, PhotoResponse{ID: ref.ID, Description: ref.Description})
	}
	return list
}

// SweepPhotos removes, every so often, the photos that are nobody's any
// more: never sent within a day, or whose message or chat is gone. Their
// files first, then their rows; a photo whose files could not all be
// removed is tried again the next time.
func SweepPhotos(ctx context.Context, env *Env) {
	ticker := time.NewTicker(constants.PhotoSweepEvery)
	defer ticker.Stop()
	for {
		sweepPhotos(ctx, env.Photos, env.deletePhotoFiles)
		if env.VoiceNotes != nil {
			sweepVoiceNotes(ctx, env.VoiceNotes, env.deleteVoiceNoteFile)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func sweepPhotos(ctx context.Context, photos repositories.PhotosInterface, deleteFiles func(*entities.Photo) error) {
	for {
		stale, err := photos.Stale(ctx, time.Now().UTC().Add(-constants.PhotoUnsentFor), 200)
		if err != nil {
			log.Println("photos: ", err)
			return
		}
		removed := 0
		for _, p := range stale {
			if err := deleteFiles(p); err != nil {
				log.Printf("photo %d: %v", p.ID, err)
				continue
			}
			if err := photos.Delete(ctx, p.ID); err != nil {
				log.Printf("photo %d: %v", p.ID, err)
				continue
			}
			removed++
		}
		if len(stale) < 200 || removed == 0 {
			return
		}
	}
}

func photoIDs(refs []entities.PhotoRef) []int64 {
	ids := make([]int64, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.ID)
	}
	return ids
}

// reportedCopies copies the photos and voice notes of the messages
// somebody reports into the report (docs/messages.md#reports): those of a
// message picked, a photo in its medium size, opened with the chat's key
// and sealed again with a key of the report's own, under
// servicecalls.ReportedPhotosPrefix. So they stay as long as the report,
// whatever becomes of the message and its chat; moderation-service, which
// holds the server's key too, opens them for the administrators. Those of
// the messages around them are only counted: they are not what was
// reported.
type reportedCopies struct {
	env  *Env
	chat *entities.Chat
	// One folder and one key for the report, made at its first photo.
	folder string
	key    *crypt.DataKey
	sealed string
	stored []string
}

// ReportedSize is the size a report keeps: enough to judge it, and to
// read the words in a screenshot (2026-12-27).
const ReportedSize = "medium"

func (r *reportedCopies) of(ctx context.Context, messageID int64, refs []PhotoResponse, picked bool) ([]servicecalls.ExcerptPhoto, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	ids := []int64{messageID}
	rows, err := r.env.Photos.Of(ctx, r.chat.ID, ids)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*entities.Photo{}
	for _, p := range rows {
		byID[p.ID] = p
	}
	list := []servicecalls.ExcerptPhoto{}
	for n, ref := range refs {
		p, ok := byID[ref.ID]
		if !ok {
			continue
		}
		item := servicecalls.ExcerptPhoto{Mimetype: p.Mimetype, Width: p.Width, Height: p.Height, Description: ref.Description}
		if picked {
			path, err := r.copy(p, messageID, n)
			if err != nil {
				return nil, err
			}
			item.Path, item.Key = path, r.sealed
		}
		list = append(list, item)
	}
	return list, nil
}

func (r *reportedCopies) copy(p *entities.Photo, messageID int64, n int) (string, error) {
	plain, err := r.env.openPhoto(r.chat, p, ReportedSize)
	if err != nil {
		return "", fmt.Errorf("to report: %w", err)
	}
	return r.store(fmt.Sprintf("%d_%d.%s", messageID, n, constants.PhotoExtension), plain)
}

// voiceNote is the voice note of a message in the report: that of a
// message picked copied as its photos are, whole, for it is small; that
// of the others only said to be there, with how long it plays.
func (r *reportedCopies) voiceNote(ctx context.Context, messageID int64, ref *VoiceNoteResponse, picked bool) (*servicecalls.ExcerptVoiceNote, error) {
	if ref == nil {
		return nil, nil
	}
	rows, err := r.env.VoiceNotes.Of(ctx, r.chat.ID, []int64{messageID})
	if err != nil {
		return nil, err
	}
	for _, v := range rows {
		if v.ID != ref.ID {
			continue
		}
		item := &servicecalls.ExcerptVoiceNote{Duration: int(math.Round(float64(v.DurationMS) / 1000)), Peaks: v.Peaks}
		if picked {
			plain, err := r.env.openVoiceNote(r.chat, v)
			if err != nil {
				return nil, fmt.Errorf("to report: %w", err)
			}
			if item.Path, err = r.store(fmt.Sprintf("%d.m4a", messageID), plain); err != nil {
				return nil, err
			}
			item.Key = r.sealed
		}
		return item, nil
	}
	return nil, nil
}

// store seals a copy with the report's key, made at its first, bound to
// where it is kept in the report's folder.
func (r *reportedCopies) store(name string, plain []byte) (string, error) {
	if r.key == nil {
		folder := make([]byte, 16)
		if _, err := rand.Read(folder); err != nil {
			return "", err
		}
		sealed, _, key, err := r.env.Keys.New()
		if err != nil {
			return "", err
		}
		r.folder = servicecalls.ReportedPhotosPrefix + hex.EncodeToString(folder) + "/"
		r.key, r.sealed = key, sealed
	}
	path := r.folder + name
	sealed, err := r.key.Seal(plain, servicecalls.ReportedPhotoBound(path))
	if err != nil {
		return "", err
	}
	add := libs_services.NewFileRequest().Add
	add.Path = path
	add.Content = sealed
	add.Mimetype = "application/octet-stream"
	add.Size = int64(len(sealed))
	if _, err := r.env.Srv.FilesGRPC.Add(add); err != nil {
		return "", err
	}
	r.stored = append(r.stored, path)
	return path, nil
}

// undo removes what was copied, when the report cannot be made.
func (r *reportedCopies) undo() {
	for _, path := range r.stored {
		del := libs_services.NewFileRequest().Delete
		del.Path = path
		_ = r.env.Srv.FilesGRPC.Delete(del)
	}
}
