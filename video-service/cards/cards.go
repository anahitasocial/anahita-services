// Package cards makes an audio post's listening card (roadmap row 184 of
// anahita-web): its picture fetched from storage, the card drawn with
// ffmpeg (encode.Card), and kept where anahita-libs/videos says, named by
// the picture it was drawn from. The worker makes one when it makes the
// post; the API makes one when a card is asked for that is not there yet,
// after the post's cover changed.
package cards

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"anahita-libs/videos"
)

// pictureMax is the most a picture a card is drawn from may be: every one
// is the site's own, a cover or a profile photo, made far smaller.
const pictureMax = 25 << 20

// Transfers are the addresses storage is read from and written to.
type Transfers interface {
	DownloadURL(key string) (string, error)
	UploadURL(key, contentType string) (string, error)
}

// Maker makes cards.
type Maker struct {
	Transfers Transfers
	Client    *http.Client
	// Draws one: encode.Card, or a stand-in in tests.
	Draw func(ctx context.Context, picture, out, length string) error
	// Where to work; the system's temporary folder when empty.
	Dir string
}

// Make draws the card from the stored picture `source` (none when empty)
// for a sound of `seconds`, and keeps it at `key`.
func (m Maker) Make(ctx context.Context, source, key string, seconds float64) error {
	dir, err := os.MkdirTemp(m.Dir, "card-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	picture := ""
	if source != "" {
		picture = filepath.Join(dir, "picture")
		if err := m.fetch(ctx, source, picture); err != nil {
			// Drawn with a plain square rather than not at all.
			picture = ""
		}
	}

	out := filepath.Join(dir, "card.jpg")
	if err := m.Draw(ctx, picture, out, videos.Clock(seconds)); err != nil {
		return err
	}
	return m.store(ctx, out, key)
}

func (m Maker) client() *http.Client {
	if m.Client != nil {
		return m.Client
	}
	return &http.Client{Timeout: time.Minute}
}

func (m Maker) fetch(ctx context.Context, key, path string) error {
	address, err := m.Transfers.DownloadURL(key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	res, err := m.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the picture %s answered %d", key, res.StatusCode)
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(file, io.LimitReader(res.Body, pictureMax))
	return err
}

func (m Maker) store(ctx context.Context, path, key string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return err
	}
	address, err := m.Transfers.UploadURL(key, "image/jpeg")
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, address, file)
	if err != nil {
		return err
	}
	req.ContentLength = stat.Size()
	req.Header.Set("Content-Type", "image/jpeg")
	res, err := m.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("storing %s answered %d", key, res.StatusCode)
	}
	return nil
}
