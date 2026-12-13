package shell

import (
	"bytes"
	"compress/gzip"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// The build's scripts and styles, sent compressed to a browser that can
// take them: the web app's scripts are 2.5 MB as they are and about a third
// of that compressed, which a first visit on a mobile feels most. Each file
// is compressed once, when it is first asked for, and kept: a file under
// /static/ is named by what is in it, so it never changes under its name.

// What is worth compressing; pictures and fonts are compressed already.
var compressible = map[string]bool{
	".js": true, ".mjs": true, ".css": true, ".map": true,
	".json": true, ".svg": true, ".txt": true, ".webmanifest": true,
}

// What was compressed, by file name.
var compressed sync.Map

// sendCompressed sends a file of the build compressed, and says whether it
// did: not when the browser takes no gzip, the file is not worth it, or it
// cannot be read.
func sendCompressed(w http.ResponseWriter, r *http.Request, name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if !compressible[ext] || !acceptsGzip(r) {
		return false
	}

	body, ok := compressed.Load(name)
	if !ok {
		raw, err := os.ReadFile(name)
		if err != nil {
			return false
		}
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(raw)
		zw.Close()
		body, _ = compressed.LoadOrStore(name, buf.Bytes())
	}
	data := body.([]byte)

	if kind := mime.TypeByExtension(ext); kind != "" {
		w.Header().Set("Content-Type", kind)
	}
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Add("Vary", "Accept-Encoding")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method != http.MethodHead {
		w.Write(data)
	}
	return true
}

// acceptsGzip says the browser takes gzip: named in Accept-Encoding, and
// not with a weight of 0.
func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		weight := strings.TrimPrefix(strings.ReplaceAll(params, " ", ""), "q=")
		if q, err := strconv.ParseFloat(weight, 64); err == nil && q == 0 {
			return false
		}
		return true
	}
	return false
}
