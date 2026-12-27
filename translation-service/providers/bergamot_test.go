package providers

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// TestMain lets the test binary stand in for Node running the helper: with
// BERGAMOT_FAKE_HELPER set, it reads requests and answers each text with the
// route it went by.
func TestMain(m *testing.M) {
	if os.Getenv("BERGAMOT_FAKE_HELPER") == "" {
		os.Exit(m.Run())
	}
	out := json.NewEncoder(os.Stdout)
	out.Encode(map[string]any{"id": 0, "ready": true})
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		var req struct {
			ID     int     `json:"id"`
			Models []model `json:"models"`
			Texts  []string
		}
		json.Unmarshal(in.Bytes(), &req)
		var route []string
		for _, m := range req.Models {
			for _, file := range m.Files {
				if _, err := os.Stat(file); err != nil {
					out.Encode(map[string]any{"id": req.ID, "error": "no " + file})
					goto next
				}
			}
			route = append(route, m.From+">"+m.To)
		}
		{
			texts := make([]string, len(req.Texts))
			for i, t := range req.Texts {
				texts[i] = strings.Join(route, ",") + ":" + t
			}
			out.Encode(map[string]any{"id": req.ID, "texts": texts, "rss": 100})
		}
	next:
	}
	os.Exit(0)
}

// remoteSettings is Mozilla's Remote Settings as the test needs it, with the
// pairs given, and how many files were fetched.
func remoteSettings(t *testing.T, pairs ...string) (*httptest.Server, *int32) {
	t.Helper()
	var fetched int32
	files := map[string][]byte{}
	var records []map[string]any
	add := func(name, kind, from, to, arch, version string) map[string]any {
		data := []byte(name + " " + kind)
		enc, _ := zstd.NewWriter(nil)
		packed := enc.EncodeAll(data, nil)
		files["/files/"+name+"."+kind] = packed
		sum := sha256.Sum256(packed)
		unpacked := sha256.Sum256(data)
		r := map[string]any{
			"name": name + "." + kind, "version": version, "fileType": kind, "architecture": arch,
			"sourceLanguage": from, "targetLanguage": to, "filter_expression": "",
			"decompressedHash": hex.EncodeToString(unpacked[:]),
			"attachment":       map[string]any{"hash": hex.EncodeToString(sum[:]), "location": name + "." + kind},
		}
		return r
	}
	for _, pair := range pairs {
		from, to := splitPair(pair)
		for _, kind := range []string{"model", "lex", "vocab"} {
			records = append(records, add(pair+"-base", kind, from, to, "base-memory", "3.1"))
			records = append(records, add(pair+"-tiny", kind, from, to, "tiny", "3.1"))
		}
	}
	// An alpha, and one of another major version, never chosen.
	records = append(records, add("fr-en-alpha", "model", "fr", "en", "base-memory", "3.9a1"))
	engine := add("engine", "wasm", "", "", "", "4.0")
	engine["name"] = "bergamot-translator"

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/":
			fmt.Fprintf(w, `{"capabilities":{"attachments":{"base_url":"%s/files/"}}}`, server.URL)
		case strings.HasSuffix(r.URL.Path, "translations-models-v2/records"):
			json.NewEncoder(w).Encode(map[string]any{"data": records})
		case strings.HasSuffix(r.URL.Path, "translations-wasm-v2/records"):
			json.NewEncoder(w).Encode(map[string]any{"data": []any{engine}})
		case files[r.URL.Path] != nil:
			atomic.AddInt32(&fetched, 1)
			w.Write(files[r.URL.Path])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, &fetched
}

func fakeBergamot(t *testing.T, server string) *Bergamot {
	t.Setenv("BERGAMOT_FAKE_HELPER", "1")
	return NewBergamot(BergamotSettings{
		Server: server + "/v1",
		Dir:    t.TempDir(),
		Node:   os.Args[0],
		Helper: "-test.run=^$",
	})
}

func TestBergamotLanguagesGoThroughEnglish(t *testing.T) {
	server, _ := remoteSettings(t, "fr-en", "en-fr", "en-de", "zh-Hant-en")
	got, err := fakeBergamot(t, server.URL).Languages(context.Background())
	want := Languages{From: []string{"en", "fr", "zh"}, To: []string{"de", "en", "fr"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestBergamotTranslates(t *testing.T) {
	server, fetched := remoteSettings(t, "fr-en", "en-de")
	b := fakeBergamot(t, server.URL)

	got, err := b.Translate(context.Background(), []string{`Bonjour <x i="0"></x>`}, "fr", "en-CA")
	if err != nil || got[0] != `fr>en:Bonjour <x i="0">0</x>` {
		t.Fatalf("got %q, %v", got, err)
	}
	// The engine and the pair's three files, the larger model.
	if *fetched != 4 {
		t.Fatalf("fetched %d files, want 4", *fetched)
	}
	kept, _ := os.ReadFile(filepath.Join(b.settings.Dir, "models", "fr-en", "base-memory-3.1", "model"))
	if string(kept) != "fr-en-base model" {
		t.Fatalf("kept %q", kept)
	}

	got, err = b.Translate(context.Background(), []string{"Bonjour"}, "fr", "de")
	if err != nil || got[0] != "fr>en,en>de:Bonjour" {
		t.Fatalf("through English: got %q, %v", got, err)
	}
	if *fetched != 7 {
		t.Fatalf("fetched %d files, want 7: each only once", *fetched)
	}
}

func TestBergamotHasNoSuchPair(t *testing.T) {
	server, _ := remoteSettings(t, "fr-en")
	_, err := fakeBergamot(t, server.URL).Translate(context.Background(), []string{"x"}, "en", "fa")
	if !errors.Is(err, ErrPair) {
		t.Fatalf("got %v, want ErrPair", err)
	}
}

func TestBergamotRefusesAFileThatIsNotListed(t *testing.T) {
	server, _ := remoteSettings(t, "fr-en")
	b := fakeBergamot(t, server.URL)
	c, err := b.read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r := c.pairs["fr-en"]["model"]
	r.Attachment.Hash = strings.Repeat("0", 64)
	if _, err := b.keep(context.Background(), c, r, "bad"); !errors.Is(err, ErrDown) {
		t.Fatalf("got %v, want ErrDown", err)
	}
	if _, err := os.Stat(filepath.Join(b.settings.Dir, "bad")); err == nil {
		t.Fatal("a file that is not what Mozilla lists was kept")
	}
}

func TestMozillaCodes(t *testing.T) {
	for tag, want := range map[string]string{"fr-CA": "fr", "zh": "zh-Hans", "zh-TW": "zh-Hant", "pt-BR": "pt"} {
		if got := mozilla(tag); got != want {
			t.Errorf("%s: got %s, want %s", tag, got, want)
		}
	}
}

func TestBergamotKeepsNothingOutsideItsDirectory(t *testing.T) {
	b := NewBergamot(BergamotSettings{Dir: t.TempDir()})
	c := &catalogue{attachments: "https://cdn.example/"}
	for _, name := range []string{"../escaped", "models/../../escaped", "..", ".", "/etc/escaped", "", "a..b"} {
		if _, err := b.keep(context.Background(), c, record{Name: name}, name); !errors.Is(err, ErrDown) ||
			!strings.Contains(err.Error(), "not a name to keep") {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestBergamotTakesOnlySafeNamesFromTheCatalogue(t *testing.T) {
	files := func(source, architecture, kind string) []record {
		var records []record
		for _, k := range []string{"model", "vocab", kind} {
			r := record{Name: k, Version: "3.0", FileType: k, Architecture: architecture,
				SourceLanguage: source, TargetLanguage: "en"}
			records = append(records, r)
		}
		return records
	}
	for _, bad := range [][]record{
		files("../../x", "base-memory", "lex"),
		files("fr", "../x", "lex"),
		files("fr", "base-memory", "../../lex"),
	} {
		for pair, set := range choose(bad) {
			if !safeName.MatchString(pair[:len(pair)-len("-en")]) {
				t.Errorf("chosen: pair %s", pair)
			}
			for kind, r := range set {
				if !safeName.MatchString(kind) || !safeName.MatchString(r.Architecture) {
					t.Errorf("chosen: %s %s %+v", pair, kind, r)
				}
			}
		}
	}
	if stableVersion.MatchString("4.0/../../x") {
		t.Error("an engine version with a path in it passes")
	}
}

func TestBergamotFetchesOnlyUnderItsAttachments(t *testing.T) {
	for _, location := range []string{"", "/etc/passwd", "../x", "a/../../x", "http://elsewhere/x", "//elsewhere/x", "a?b", `a\b`} {
		if got, err := attachment("https://cdn.example/files/", location); err == nil {
			t.Errorf("%q fetched from %s", location, got)
		}
	}
	got, err := attachment("https://cdn.example/files/", "main-workspace/translations/abc.zst")
	if err != nil || got != "https://cdn.example/files/main-workspace/translations/abc.zst" {
		t.Errorf("a file's address: %q, %v", got, err)
	}

	b := NewBergamot(BergamotSettings{Dir: t.TempDir()})
	for _, base := range []string{"http://cdn.example/", "file:///etc/", "https://user:pw@cdn.example/", "ftp://cdn.example/"} {
		if _, ok := b.allowedBase(base); ok {
			t.Errorf("attachments at %s were taken", base)
		}
	}
	if got, ok := b.allowedBase("https://cdn.example/files"); !ok || got != "https://cdn.example/files/" {
		t.Errorf("HTTPS attachments: %q, %v", got, ok)
	}
	local := NewBergamot(BergamotSettings{Dir: t.TempDir(), Server: "http://mirror.example/v1"})
	if _, ok := local.allowedBase("http://mirror.example/files/"); !ok {
		t.Error("an operator's own HTTP mirror was refused")
	}
}

func TestBergamotRefusesAFileThatUnpacksTooLarge(t *testing.T) {
	var packed strings.Builder
	w, _ := zstd.NewWriter(&packed)
	w.Write(make([]byte, mostUnpacked+1))
	w.Close()
	sum := sha256.Sum256([]byte(packed.String()))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, packed.String())
	}))
	defer server.Close()
	dir := t.TempDir()
	b := NewBergamot(BergamotSettings{Dir: dir, Server: server.URL})
	c := &catalogue{attachments: server.URL + "/"}
	r := record{Name: "big"}
	r.Attachment.Location = "big.zst"
	r.Attachment.Hash = hex.EncodeToString(sum[:])
	if _, err := b.keep(context.Background(), c, r, "models/big"); !errors.Is(err, ErrDown) {
		t.Fatalf("a file that unpacks past the limit: %v", err)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "models", "*"))
	if len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestBergamotTakesTheDesktopModels(t *testing.T) {
	set := func(source, architecture, version, filter string) []record {
		var records []record
		for _, k := range []string{"model", "vocab", "lex"} {
			records = append(records, record{Name: k, Version: version, FileType: k, Architecture: architecture,
				SourceLanguage: source, TargetLanguage: "en", FilterExpression: filter})
		}
		return records
	}
	var records []record
	records = append(records, set("ja", "base", "3.0", "env.appinfo.OS != 'Android'")...)
	records = append(records, set("ja", "base-memory", "3.1", "env.appinfo.OS == 'Android'")...)
	records = append(records, set("nb", "tiny", "3.0", "env.channel == 'default' || env.channel == 'nightly'")...)
	chosen := choose(records)
	if ja := chosen["ja-en"]; ja == nil || ja["model"].Architecture != "base" {
		t.Errorf("Japanese into English: %+v", ja)
	}
	if chosen["nb-en"] != nil {
		t.Error("a model for test builds of Firefox was taken")
	}
}
