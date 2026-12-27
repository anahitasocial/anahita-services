package handlers

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/images"
	"anahita-libs/responses"
	"message/constants"
	"message/data/entities"

	"github.com/labstack/echo/v4"
)

// A chat's photo: given by an admin, in a chat of three or more, and seen
// by its followers alone. It is stored in the sizes a profile photo is,
// in a folder of the chat's own, and every address to it lasts a short
// while, so that it is never seen by anybody the chat does not show it to.

// Why a file was refused, in the words identity-image-service uses for
// the same refusals, so that a client handles them once.
const (
	RefusedFileRequired    = "file_required"
	RefusedFileUnsupported = "file_unsupported"
	RefusedFileTooLarge    = "file_too_large"
	RefusedFileUnreadable  = "file_unreadable"
)

func init() {
	refusedDescriptions[RefusedFileRequired] = "the form has no file in its `avatar` field, or a photo's in its `photo` field"
	refusedDescriptions[RefusedFileUnsupported] = "the file is not a picture this server takes"
	refusedDescriptions[RefusedFileTooLarge] = "the picture is larger than 10 MB, or than 50 million pixels"
	refusedDescriptions[RefusedFileUnreadable] = "the picture cannot be read"
}

// avatarPaths are where each size of a chat's photo is stored, by size.
func avatarPaths(chatID int64, filename string) map[string]string {
	paths := map[string]string{}
	name, ext, ok := strings.Cut(filename, ".")
	if filename == "" || !ok {
		return paths
	}
	folder := fmt.Sprintf(constants.AvatarFolder, chatID)
	for _, size := range constants.AvatarSizes {
		paths[size.Name] = fmt.Sprintf("%s%s_%s.%s", folder, name, size.Name, ext)
	}
	return paths
}

// avatarURLs are the addresses, lasting a short while, of each size of a
// chat's photo; nil when it has none.
func (env *Env) avatarURLs(chat *entities.Chat) map[string]responses.Image {
	paths := avatarPaths(chat.ID, chat.AvatarFilename)
	if len(paths) == 0 {
		return nil
	}
	sizes := make([]string, 0, len(constants.AvatarSizes))
	list := make([]string, 0, len(constants.AvatarSizes))
	for _, size := range constants.AvatarSizes {
		sizes = append(sizes, size.Name)
		list = append(list, paths[size.Name])
	}
	urls, err := env.Srv.FilesGRPC.BatchPresign(list)
	if err != nil || len(urls) != len(list) {
		log.Printf("chat %d's photo: %v", chat.ID, err)
		return nil
	}
	images := map[string]an_entities.AnahitaNodeImage{}
	for i, size := range constants.AvatarSizes {
		height := 0
		if size.Square {
			height = size.Width
		}
		images[sizes[i]] = an_entities.AnahitaNodeImage{
			Url:  urls[i],
			Size: an_entities.AnahitaNodeImageSize{Width: size.Width, Height: height},
		}
	}
	return responses.NewAvatar(images)
}

// deleteAvatar removes every size of a photo a chat named, which nothing
// names any more.
func (env *Env) deleteAvatar(chatID int64, filename string) {
	for _, path := range avatarPaths(chatID, filename) {
		req := libs_services.NewFileRequest().Delete
		req.Path = path
		if err := env.Srv.FilesGRPC.Delete(req); err != nil {
			log.Printf("chat %d's photo %s: %v", chatID, path, err)
		}
	}
}

// discard lets go of what a deleted chat kept outside its rows: its key,
// held open, and its photo.
func (env *Env) discard(chat *entities.Chat) {
	env.Keys.Forget(chat.ID)
	if chat.AvatarFilename != "" {
		env.deleteAvatar(chat.ID, chat.AvatarFilename)
	}
}

// AvatarAdd gives a chat a photo, in place of any it had: each size is
// stored first, then the chat names it, then the one before is removed, so
// that nothing is left half done.
func (h *ChatHandler) AvatarAdd(c echo.Context) error {
	req := &ChatRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}

	header, err := c.FormFile("avatar")
	if err != nil || header == nil {
		return refuse(c, http.StatusBadRequest, RefusedFileRequired)
	}
	opened, err := header.Open()
	if err != nil {
		return refuse(c, http.StatusBadRequest, RefusedFileUnreadable)
	}
	defer opened.Close()
	content, err := io.ReadAll(io.LimitReader(opened, constants.AvatarMaxBytes+1))
	if err != nil {
		return refuse(c, http.StatusBadRequest, RefusedFileUnreadable)
	}
	content, mimeType, err := images.Accept(content, constants.AvatarMaxBytes, constants.AvatarMaxPixels)
	switch {
	case err == nil:
	case errors.Is(err, images.ErrUnsupported):
		return refuse(c, http.StatusUnsupportedMediaType, RefusedFileUnsupported)
	case errors.Is(err, images.ErrTooLarge):
		return refuse(c, http.StatusRequestEntityTooLarge, RefusedFileTooLarge)
	default:
		return refuse(c, http.StatusBadRequest, RefusedFileUnreadable)
	}

	filename, err := images.GenerateUniqueFilename(mimeType)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	paths := avatarPaths(chat.ID, filename)

	// Brought down once to the widest size, and every size made from that.
	widest := 0
	for _, size := range constants.AvatarSizes {
		widest = max(widest, size.Width)
	}
	largest, err := images.FitImage(content, widest)
	if err != nil {
		return refuse(c, http.StatusBadRequest, RefusedFileUnreadable)
	}
	stored := []string{}
	undo := func() {
		for _, path := range stored {
			del := libs_services.NewFileRequest().Delete
			del.Path = path
			_ = h.Srv.FilesGRPC.Delete(del)
		}
	}
	for _, size := range constants.AvatarSizes {
		var resized []byte
		if size.Square {
			resized, err = images.SquareImage(largest, size.Width)
		} else {
			resized, err = images.FitImage(largest, size.Width)
		}
		if err != nil {
			undo()
			return refuse(c, http.StatusBadRequest, RefusedFileUnreadable)
		}
		if len(resized) > constants.AvatarMaxStored {
			undo()
			return refuse(c, http.StatusRequestEntityTooLarge, RefusedFileTooLarge)
		}
		add := libs_services.NewFileRequest().Add
		add.Path = paths[size.Name]
		add.Content = resized
		add.Mimetype = mimeType
		add.Size = int64(len(resized))
		if _, err := h.Srv.FilesGRPC.Add(add); err != nil {
			log.Println(err)
			undo()
			return c.NoContent(http.StatusInternalServerError)
		}
		stored = append(stored, add.Path)
	}

	if err := h.Chats.EditAvatar(c.Request().Context(), chat.ID, filename); err != nil {
		log.Println(err)
		undo()
		return c.NoContent(http.StatusInternalServerError)
	}
	if chat.AvatarFilename != "" {
		h.deleteAvatar(chat.ID, chat.AvatarFilename)
	}
	return h.reread(c, chat.ID)
}

// AvatarDelete takes a chat's photo away: the chat stops naming it first,
// and its sizes are removed after.
func (h *ChatHandler) AvatarDelete(c echo.Context) error {
	req := &ChatRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}
	if chat.AvatarFilename == "" {
		return c.NoContent(http.StatusNoContent)
	}
	if err := h.Chats.EditAvatar(c.Request().Context(), chat.ID, ""); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.deleteAvatar(chat.ID, chat.AvatarFilename)
	return c.NoContent(http.StatusNoContent)
}
