package shell

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The build's scripts go out compressed to a browser that takes gzip, the
// same bytes once opened; pictures, and a browser that takes none, as they
// are.
func TestStaticScriptsAreSentCompressed(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "static"), 0o755)
	script := strings.Repeat("console.log('anahita');\n", 400)
	os.WriteFile(filepath.Join(dir, "static", "app-1.js"), []byte(script), 0o644)
	os.WriteFile(filepath.Join(dir, "static", "logo-1.png"), []byte("\x89PNG not really"), 0o644)
	s := &Server{Dir: dir}

	ask := func(path, encoding string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if encoding != "" {
			r.Header.Set("Accept-Encoding", encoding)
		}
		w := httptest.NewRecorder()
		if !s.file(w, r, path) {
			t.Fatalf("%s not sent as a file", path)
		}
		return w
	}

	w := ask("/static/app-1.js", "gzip, deflate, br")
	if w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("not compressed: %v", w.Header())
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
		t.Errorf("type %q", w.Header().Get("Content-Type"))
	}
	if w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Errorf("cache %q", w.Header().Get("Cache-Control"))
	}
	if w.Body.Len() >= len(script)/4 {
		t.Errorf("%d bytes compressed from %d", w.Body.Len(), len(script))
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	opened, _ := io.ReadAll(zr)
	if string(opened) != script {
		t.Error("opened, it is not the script")
	}

	if w := ask("/static/app-1.js", ""); w.Header().Get("Content-Encoding") != "" || w.Body.String() != script {
		t.Error("a browser taking no gzip got it compressed")
	}
	if w := ask("/static/app-1.js", "gzip;q=0, br"); w.Header().Get("Content-Encoding") != "" {
		t.Error("gzip with a weight of 0 was sent")
	}
	if w := ask("/static/logo-1.png", "gzip"); w.Header().Get("Content-Encoding") != "" {
		t.Error("a picture was compressed")
	}
}
