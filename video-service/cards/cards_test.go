package cards

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type transfers struct{ base string }

func (t transfers) DownloadURL(key string) (string, error) { return t.base + "/get/" + key, nil }
func (t transfers) UploadURL(key, contentType string) (string, error) {
	return t.base + "/put/" + key, nil
}

func TestACardIsDrawnFromItsPictureAndKept(t *testing.T) {
	stored := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/get/covers/"):
			w.Write([]byte("a picture"))
		case r.Method == http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			stored[strings.TrimPrefix(r.URL.Path, "/put/")] = string(body)
		}
	}))
	defer server.Close()

	var drawnFrom, drawnLength string
	m := Maker{
		Transfers: transfers{server.URL},
		Draw: func(ctx context.Context, picture, out, length string) error {
			drawnLength = length
			if picture != "" {
				b, _ := os.ReadFile(picture)
				drawnFrom = string(b)
			} else {
				drawnFrom = ""
			}
			return os.WriteFile(out, []byte("a card"), 0o600)
		},
	}

	if err := m.Make(context.Background(), "covers/a.jpg", "videos/5/u1/card-x.jpg", 20.2); err != nil {
		t.Fatal(err)
	}
	if drawnFrom != "a picture" || drawnLength != "0:20" || stored["videos/5/u1/card-x.jpg"] != "a card" {
		t.Errorf("drawn from %q at %q, kept %v", drawnFrom, drawnLength, stored)
	}

	// A picture that cannot be read: a plain square, not nothing.
	if err := m.Make(context.Background(), "avatars/gone.jpg", "videos/5/u1/card-y.jpg", 3727); err != nil {
		t.Fatal(err)
	}
	if drawnFrom != "" || drawnLength != "1:02:07" || stored["videos/5/u1/card-y.jpg"] != "a card" {
		t.Errorf("drawn from %q at %q", drawnFrom, drawnLength)
	}
}
