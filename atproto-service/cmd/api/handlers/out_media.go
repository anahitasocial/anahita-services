package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/images"
	"anahita-libs/linkpreviews"
	"anahita-libs/videos"
	"atproto/bsky"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// withVideo gives a post the video of a video post: a size no taller than
// 720 and no heavier than Bluesky takes, read from this installation's
// storage a part at a time and given to Bluesky's video service, which
// makes it ready to play (roadmap row 188 of anahita-web). A video too
// long or too heavy to send, or one Bluesky would not take, goes as a card
// that leads to it, with its poster.
func (h *Handlers) withVideo(ctx context.Context, post *bsky.OutPost, note *entities.AnahitaNode, upload uploader, video videoUploader) error {
	clip := videos.FromMeta(note.Meta)
	if clip == nil {
		return nil
	}
	if file := clip.Shared(bsky.VideoMax); file != nil && clip.Duration <= bsky.VideoSecondsMax {
		blob, err := h.sendVideo(ctx, note, file.Key, file.Bytes, video)
		if err != nil {
			return err
		}
		if blob != nil {
			post.WithVideo(blob, file.Width, file.Height)
			h.withCaptions(post, note, clip, upload)
			return nil
		}
	}

	title := strings.TrimSpace(note.Name)
	if title == "" {
		title = h.Site.Web(fmt.Sprintf("/videos/%d", note.ID))
	}
	var poster *bsky.OutBlob
	if clip.Poster != "" && h.Keeper != nil && h.Keeper.Files != nil {
		if content, mimeType := h.stored(clip.Poster); content != nil {
			poster, _ = upload(content, mimeType)
		}
	}
	post.WithCard(h.Site.Web(fmt.Sprintf("/videos/%d", note.ID)), title, "", poster)
	return nil
}

// withCaptions gives a post's video its captions or subtitles (roadmap
// row 231 of anahita-web): each track with a language and no larger than
// Bluesky takes, read from this installation's storage and uploaded as
// WebVTT. One with no language, a larger one, or one that cannot be read
// or uploaded is left out: the video goes without it. A video changed here
// after posting is not sent again, so the copy there keeps these.
func (h *Handlers) withCaptions(post *bsky.OutPost, note *entities.AnahitaNode, clip *videos.Video, upload uploader) {
	if h.Keeper == nil || h.Keeper.Files == nil {
		return
	}
	for _, caption := range clip.Captions {
		if caption.Lang == "" || caption.Bytes > bsky.CaptionMaxBytes {
			continue
		}
		read := services.NewFileRequest().Read
		read.Path = caption.Key
		file, err := h.Keeper.Files.Read(read)
		if err != nil || file == nil || len(file.Content) == 0 || len(file.Content) > bsky.CaptionMaxBytes {
			log.Printf("post %d: captions in %s not sent: %v", note.ID, caption.Lang, err)
			continue
		}
		blob, err := upload(file.Content, videos.MimeCaptions)
		if err != nil {
			log.Printf("post %d: captions in %s not taken: %v", note.ID, caption.Lang, err)
			continue
		}
		if !post.WithCaption(caption.Lang, blob) {
			return
		}
	}
}

// uploader gives a file to the account's server.
type uploader func(content []byte, mimeType string) (*bsky.OutBlob, error)

// videoUploader gives a video of `size` bytes to Bluesky, read a part at a
// time (bsky.UploadVideo).
type videoUploader func(ctx context.Context, size int64, read bsky.VideoPart) (*bsky.OutBlob, error)

// videoBudget is how long sending one video and its being made ready may
// take before it goes as a card instead. What waits to be written is taken
// ten at a time and handed out again after ten minutes, so one video may
// not hold the rest for long.
const videoBudget = 5 * time.Minute

// errStorage is this installation's storage not giving a file: it may be
// back in a moment, and what is written is tried again.
var errStorage = errors.New("storage did not give the file")

// withSound gives an audio post its sound as a video, its picture still
// (roadmap row 188 of anahita-web): Bluesky takes no sound. False when it
// has none, or Bluesky would not take it: it goes as its listening card.
func (h *Handlers) withSound(ctx context.Context, post *bsky.OutPost, note *entities.AnahitaNode, video videoUploader) (bool, error) {
	audio := videos.AudioFromMeta(note.Meta)
	if audio == nil || audio.Still == "" || audio.Duration > bsky.VideoSecondsMax {
		return false, nil
	}
	blob, err := h.sendVideo(ctx, note, audio.Still, audio.StillBytes, video)
	if err != nil || blob == nil {
		return false, err
	}
	post.WithVideo(blob, videos.StillSize, videos.StillSize)
	return true, nil
}

// sendVideo gives a video kept here to Bluesky: its file, nil and no error
// when Bluesky would not take it, or an error to try again for the
// account's token or for storage.
func (h *Handlers) sendVideo(ctx context.Context, note *entities.AnahitaNode, key string, size int64, video videoUploader) (*bsky.OutBlob, error) {
	if video == nil || h.Transfers == nil || size <= 0 || size > bsky.VideoMax {
		return nil, nil
	}
	budget, cancel := context.WithTimeout(ctx, videoBudget)
	defer cancel()
	blob, err := video(budget, size, func(ctx context.Context, offset, length int64) ([]byte, error) {
		part, err := h.fetchedPart(ctx, key, offset, length)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", errStorage, err)
		}
		return part, nil
	})
	switch {
	case errors.Is(err, bsky.ErrExpired), errors.Is(err, bsky.ErrDenied), errors.Is(err, errStorage):
		return nil, err
	case err != nil:
		log.Printf("the video of post %d was not taken by Bluesky, and goes as a card: %v", note.ID, err)
		return nil, nil
	}
	return blob, nil
}

// fetchedPart reads `length` bytes of a file kept here, from `offset`. A
// store that sends the whole of it is answered from what it sent.
func (h *Handlers) fetchedPart(ctx context.Context, key string, offset, length int64) ([]byte, error) {
	address, err := h.Transfers.DownloadURL(key)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+length-1))
	client := h.Fetch
	if client == nil {
		client = &http.Client{Timeout: bsky.VideoTimeout}
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusPartialContent:
		return io.ReadAll(io.LimitReader(res.Body, length))
	case http.StatusOK:
		if _, err := io.CopyN(io.Discard, res.Body, offset); err != nil {
			return nil, err
		}
		return io.ReadAll(io.LimitReader(res.Body, length))
	}
	return nil, fmt.Errorf("reading %s answered %d", key, res.StatusCode)
}

// errPicturesNotThere is a photo post whose pictures are not listed yet:
// it is said to be made a moment before they are, and is tried again.
var errPicturesNotThere = errors.New("the post's pictures are not there yet")

// withPictures gives a post the pictures of a photo post: read from this
// installation's storage, made small enough for Bluesky to take, and
// given to the account's server; and whether it has more than Bluesky
// takes.
func (h *Handlers) withPictures(post *bsky.OutPost, note *entities.AnahitaNode, upload uploader) (bool, error) {
	if h.Keeper == nil || h.Keeper.PhotoFiles == nil || h.Keeper.Files == nil {
		return false, nil
	}

	var files []*entities.PhotoFile
	for waited := time.Duration(0); ; waited += time.Second {
		var err error
		if files, err = h.Keeper.PhotoFiles.BrowsePhotoFiles([]int64{note.ID}); err != nil {
			return false, err
		}
		if len(files) > 0 {
			break
		}
		if waited >= h.PicturesWait {
			return false, errPicturesNotThere
		}
		time.Sleep(time.Second)
	}

	for _, file := range files {
		if len(post.Embed.GetImages()) >= bsky.ImagesMax {
			break
		}
		sizes, err := note.PortraitsFor(file.Filename)
		if err != nil {
			continue
		}
		content, mimeType := h.stored(sizes[entities.PortraitSizeOriginal].Url)
		if content == nil {
			continue
		}
		blob, err := upload(content, mimeType)
		if errors.Is(err, bsky.ErrExpired) || errors.Is(err, bsky.ErrDenied) {
			return false, err
		}
		if err != nil {
			log.Printf("a picture of post %d was not taken by Bluesky: %v", note.ID, err)
			continue
		}
		post.AddImage(blob, file.AltText, file.Width, file.Height)
	}
	return len(files) > bsky.ImagesMax, nil
}

// coverPicture is a post's cover, given to the account's server for its
// card, or nil.
func (h *Handlers) coverPicture(note *entities.AnahitaNode, upload uploader) *bsky.OutBlob {
	if note.CoverFilename == "" || h.Keeper == nil || h.Keeper.Files == nil {
		return nil
	}
	covers, err := note.GetCovers()
	if err != nil {
		return nil
	}
	content, mimeType := h.stored(covers[entities.CoverSizeMedium].Url)
	if content == nil {
		return nil
	}
	blob, err := upload(content, mimeType)
	if err != nil {
		return nil
	}
	return blob
}

// listenTitle is the title of an audio post's card on Bluesky: where it is
// listened to, and for how long.
func listenTitle(domain string, note *entities.AnahitaNode) string {
	title := "Listen on " + domain
	if audio := videos.AudioFromMeta(note.Meta); audio != nil && audio.Duration > 0 {
		title += " · " + videos.Clock(audio.Duration)
	}
	return title
}

// audioCard is an audio post's listening card, which the worker drew when
// it made the post, sent to Bluesky as its card's picture; its cover when
// there is no card, or nil.
func (h *Handlers) audioCard(note *entities.AnahitaNode, upload uploader) *bsky.OutBlob {
	audio := videos.AudioFromMeta(note.Meta)
	if audio == nil || h.Keeper == nil || h.Keeper.Files == nil {
		return nil
	}
	author, _ := h.Nodes.Read(note.CreatedBy)
	if key := videos.CardKey(audio, videos.CardSource(note, author, audio)); key != "" {
		if content, mimeType := h.stored(key); content != nil {
			if blob, err := upload(content, mimeType); err == nil {
				return blob
			}
		}
	}
	return h.audioCover(note, upload)
}

// audioCover is an audio post's cover, sent to Bluesky for its card, or nil.
func (h *Handlers) audioCover(note *entities.AnahitaNode, upload uploader) *bsky.OutBlob {
	audio := videos.AudioFromMeta(note.Meta)
	if audio == nil || audio.Cover == "" || h.Keeper == nil || h.Keeper.Files == nil {
		return nil
	}
	content, mimeType := h.stored(audio.Cover)
	if content == nil {
		return nil
	}
	blob, err := upload(content, mimeType)
	if err != nil {
		return nil
	}
	return blob
}

// articleOpening is what an article's card says under its title: its
// opening words, plain, near 300 characters at most.
func articleOpening(article *entities.AnahitaNode) string {
	words := strings.Join(strings.Fields(bsky.NewOutPost(article.Body, "", time.Time{}).Text), " ")
	if letters := []rune(words); len(letters) > 300 {
		cut := string(letters[:300])
		if at := strings.LastIndex(cut, " "); at > 150 {
			cut = cut[:at]
		}
		words = strings.TrimRight(cut, " ,;:.") + "…"
	}
	return words
}

// cardPicture is the picture of a link's card, given to the account's
// server, or nil: a card goes without one before a post goes late.
func (h *Handlers) cardPicture(key string, upload uploader) *bsky.OutBlob {
	if key == "" || h.Keeper == nil || h.Keeper.Files == nil {
		return nil
	}
	content, mimeType := h.stored(linkpreviews.StoragePrefix + key)
	if content == nil {
		return nil
	}
	blob, err := upload(content, mimeType)
	if err != nil {
		return nil
	}
	return blob
}

// stored reads a picture from this installation's storage, made smaller
// until it is one Bluesky takes. Nil when it is not there, or cannot be
// made small enough.
func (h *Handlers) stored(path string) ([]byte, string) {
	if path == "" {
		return nil, ""
	}
	read := services.NewFileRequest().Read
	read.Path = path
	file, err := h.Keeper.Files.Read(read)
	if err != nil || file == nil || len(file.Content) == 0 {
		return nil, ""
	}

	content := file.Content
	for _, width := range []int{0, 2048, 1600, 1280, 1024, 800, 640} {
		if width > 0 {
			if content, err = images.FitImage(file.Content, width); err != nil {
				return nil, ""
			}
		}
		if len(content) <= bsky.BlobMax {
			return content, file.Mimetype
		}
		// Still too heavy in the kind of file it is: a drawing or a
		// picture of a screen, kept without loss. As a photograph is
		// kept, it is a fraction of the weight.
		if lighter := asJPEG(content); lighter != nil && len(lighter) <= bsky.BlobMax {
			return lighter, "image/jpeg"
		}
	}
	return nil, ""
}

// asJPEG writes a picture again as a JPEG, on white where it could be
// seen through. Nil when it cannot be read.
func asJPEG(content []byte) []byte {
	decoded, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil
	}
	flat := image.NewRGBA(decoded.Bounds())
	draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), decoded, decoded.Bounds().Min, draw.Over)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, flat, &jpeg.Options{Quality: 85}); err != nil {
		return nil
	}
	return out.Bytes()
}
