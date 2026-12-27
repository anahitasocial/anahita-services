package providers

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Bergamot is the engine of Firefox's translations, with Mozilla's models,
// run by this server: nothing leaves it. Go fetches the engine and the
// models from Mozilla's Remote Settings, checks them against their hashes
// and keeps them on disk; a Node helper (bergamot/helper.js) runs the
// engine, which is WebAssembly (plans/translation.md, "How Bergamot runs").
type Bergamot struct {
	settings BergamotSettings
	client   *http.Client

	// The catalogue, read once a day.
	mu        sync.Mutex
	catalogue *catalogue
	listed    time.Time

	// One lock for each file being fetched, so that two requests for a new
	// pair fetch it once.
	fetching sync.Map

	// The helpers, one for each worker, each translating one request at a
	// time.
	helpers chan *helper
}

// BergamotSettings are what Bergamot is run with.
type BergamotSettings struct {
	// Remote Settings, where the engine and the models are listed:
	// BERGAMOT_MODELS_URL.
	Server string
	// Where the engine and the models are kept: BERGAMOT_DIR.
	Dir string
	// The helper's script, and what runs it.
	Helper string
	Node   string
	// How many translations run at once, each a helper of its own with as
	// much memory again: BERGAMOT_WORKERS.
	Workers int
}

// Mozilla's Remote Settings, and the collections read from it.
const (
	RemoteSettings     = "https://firefox.settings.services.mozilla.com/v1"
	modelsCollection   = "/buckets/main/collections/translations-models-v2/records"
	engineCollection   = "/buckets/main/collections/translations-wasm-v2/records"
	defaultAttachments = "https://firefox-settings-attachments.cdn.mozilla.net/"
)

// The versions the helper's bergamot-translator.js goes with: the engine's
// major version, and the models' it reads.
const (
	engineMajor = 4
	modelsMajor = 3
)

// A helper is started again when it has been unused this long, or holds
// this much memory: WebAssembly's memory only grows, and models load again
// from disk in a tenth of a second.
const (
	helperIdle    = 15 * time.Minute
	helperMostMB  = 1000
	helperTimeout = 2 * time.Minute
)

func NewBergamot(settings BergamotSettings) *Bergamot {
	if settings.Workers < 1 {
		settings.Workers = 1
	}
	if settings.Server == "" {
		settings.Server = RemoteSettings
	}
	if settings.Node == "" {
		settings.Node = "node"
	}
	b := &Bergamot{
		settings: settings,
		client:   &http.Client{Timeout: 5 * time.Minute},
		helpers:  make(chan *helper, settings.Workers),
	}
	for i := 0; i < settings.Workers; i++ {
		b.helpers <- &helper{bergamot: b}
	}
	go b.letGo()
	return b
}

func (b *Bergamot) Name() string { return "bergamot" }
func (b *Bergamot) Local() bool  { return true }

// record is one file in Remote Settings.
type record struct {
	Name             string `json:"name"`
	Version          string `json:"version"`
	FileType         string `json:"fileType"`
	Architecture     string `json:"architecture"`
	SourceLanguage   string `json:"sourceLanguage"`
	TargetLanguage   string `json:"targetLanguage"`
	FilterExpression string `json:"filter_expression"`
	DecompressedHash string `json:"decompressedHash"`
	Attachment       struct {
		Hash     string `json:"hash"`
		Size     int64  `json:"size"`
		Location string `json:"location"`
	} `json:"attachment"`
}

// pairFiles are the files of one model: model, lex, and vocab or srcvocab
// and trgvocab.
type pairFiles map[string]record

// catalogue is what Mozilla offers, as read.
type catalogue struct {
	attachments string
	engine      record
	// Each pair's files, by "fr-en" in Mozilla's codes.
	pairs map[string]pairFiles
}

// forUs is whether a record's filter_expression, a condition Firefox
// evaluates, holds on a server: none, or "not on Android", which Mozilla puts
// on the desktop models of pairs that have one for Android too (Japanese,
// Korean and Chinese into English, English into Korean and Russian). The
// Android models, and those for test builds of Firefox, are not ours.
func forUs(filter string) bool {
	switch strings.Join(strings.Fields(filter), " ") {
	case "", "env.appinfo.OS != 'Android'", `env.appinfo.OS != "Android"`:
		return true
	}
	return false
}

// A placeholder of package pieces, empty.
var emptyPlaceholder = regexp.MustCompile(`<x i="(\d+)"></x>`)

// A version of the models' major version, with no letters: "3.0", "3.1",
// not "3.0a1".
var stableVersion = regexp.MustCompile(`^(\d+)\.(\d+)$`)

// A name from the catalogue that becomes part of a path on disk: a pair
// ("zh-Hant-en"), an architecture, a kind of file. Letters, digits and
// dashes only, so that none climbs out of BERGAMOT_DIR.
var safeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`)

// The most a file may hold, fetched and unpacked: Mozilla's are tens of
// megabytes.
const (
	mostPacked   = 256 << 20
	mostUnpacked = 512 << 20
)

func (b *Bergamot) read(ctx context.Context) (*catalogue, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.catalogue != nil && time.Since(b.listed) < languagesKept {
		return b.catalogue, nil
	}

	c := &catalogue{attachments: defaultAttachments, pairs: map[string]pairFiles{}}

	// Where the files are, as the server says.
	var server struct {
		Capabilities struct {
			Attachments struct {
				BaseURL string `json:"base_url"`
			} `json:"attachments"`
		} `json:"capabilities"`
	}
	if err := b.getJSON(ctx, strings.TrimRight(b.settings.Server, "/")+"/", &server); err == nil &&
		server.Capabilities.Attachments.BaseURL != "" {
		if base, ok := b.allowedBase(server.Capabilities.Attachments.BaseURL); ok {
			c.attachments = base
		} else {
			log.Printf("translation: Remote Settings names attachments at an address refused; using %s", defaultAttachments)
		}
	}

	var engines struct{ Data []record }
	if err := b.getJSON(ctx, b.settings.Server+engineCollection, &engines); err != nil {
		return nil, err
	}
	for _, r := range engines.Data {
		if r.Name == "bergamot-translator" && forUs(r.FilterExpression) && major(r.Version) == engineMajor &&
			stableVersion.MatchString(r.Version) && newer(r.Version, c.engine.Version) {
			c.engine = r
		}
	}
	if c.engine.Name == "" {
		return nil, fmt.Errorf("%w: Remote Settings lists no engine %d", ErrDown, engineMajor)
	}

	var models struct{ Data []record }
	if err := b.getJSON(ctx, b.settings.Server+modelsCollection, &models); err != nil {
		return nil, err
	}
	c.pairs = choose(models.Data)

	b.catalogue, b.listed = c, time.Now()
	return c, nil
}

// choose picks each pair's files: of the models' major version and no
// test, the larger model ("base-memory") before the small one ("tiny"),
// then the newest, and only where the set is whole.
func choose(records []record) map[string]pairFiles {
	sets := map[string]pairFiles{} // by pair, architecture and version
	for _, r := range records {
		if !forUs(r.FilterExpression) || major(r.Version) != modelsMajor || !stableVersion.MatchString(r.Version) ||
			!safeName.MatchString(r.SourceLanguage) || !safeName.MatchString(r.TargetLanguage) ||
			!safeName.MatchString(r.Architecture) || !safeName.MatchString(r.FileType) {
			continue
		}
		key := r.SourceLanguage + "-" + r.TargetLanguage + "|" + r.Architecture + "|" + r.Version
		if sets[key] == nil {
			sets[key] = pairFiles{}
		}
		sets[key][r.FileType] = r
	}

	chosen := map[string]pairFiles{}
	rank := map[string]string{}
	for key, files := range sets {
		if files["model"].Name == "" || (files["vocab"].Name == "" &&
			(files["srcvocab"].Name == "" || files["trgvocab"].Name == "")) {
			continue
		}
		parts := strings.Split(key, "|")
		pair, architecture, version := parts[0], parts[1], parts[2]
		score := "0"
		if architecture == "base-memory" {
			score = "1"
		}
		score += fmt.Sprintf("%06d", versionNumber(version))
		if score > rank[pair] {
			rank[pair], chosen[pair] = score, files
		}
	}
	return chosen
}

func major(version string) int {
	n, _ := strconv.Atoi(strings.SplitN(version, ".", 2)[0])
	return n
}

func versionNumber(version string) int {
	m := stableVersion.FindStringSubmatch(version)
	if m == nil {
		return 0
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	return a*1000 + b
}

func newer(version, than string) bool {
	return than == "" || versionNumber(version) > versionNumber(than)
}

// mozilla is Mozilla's code for a language tag: Chinese is written in
// simplified or traditional characters, by region.
func mozilla(tag string) string {
	base, region, _ := strings.Cut(tag, "-")
	base = strings.ToLower(base)
	if base == "zh" {
		switch strings.ToUpper(region) {
		case "TW", "HK", "MO":
			return "zh-Hant"
		}
		return "zh-Hans"
	}
	return base
}

// ours is a code of Mozilla's as a tag without a region, as Languages are.
func ours(code string) string {
	return Base(code)
}

func (b *Bergamot) Languages(ctx context.Context) (Languages, error) {
	c, err := b.read(ctx)
	if err != nil {
		return Languages{}, err
	}
	var languages Languages
	for pair := range c.pairs {
		from, to := splitPair(pair)
		// Through English: whatever goes into English may go into
		// whatever English goes into.
		if to == "en" {
			languages.From = union(languages.From, []string{ours(from)})
			languages.To = union(languages.To, []string{"en"})
		}
		if from == "en" {
			languages.To = union(languages.To, []string{ours(to)})
			languages.From = union(languages.From, []string{"en"})
		}
	}
	slices.Sort(languages.From)
	slices.Sort(languages.To)
	return languages, nil
}

// splitPair is a pair's two codes, of which one may have a dash of its own
// ("zh-Hant-en"). One of them is always English.
func splitPair(pair string) (string, string) {
	if strings.HasPrefix(pair, "en-") {
		return "en", strings.TrimPrefix(pair, "en-")
	}
	return strings.TrimSuffix(pair, "-en"), "en"
}

// model is one model as the helper is given it.
type model struct {
	From  string            `json:"from"`
	To    string            `json:"to"`
	Files map[string]string `json:"files"`
}

func (b *Bergamot) Translate(ctx context.Context, texts []string, from, to string) ([]string, error) {
	c, err := b.read(ctx)
	if err != nil {
		return nil, err
	}
	source, target := mozilla(from), mozilla(to)

	// Straight, or through English.
	var route []string
	switch {
	case c.pairs[source+"-"+target] != nil:
		route = []string{source + "-" + target}
	case source != "en" && target != "en" && c.pairs[source+"-en"] != nil && c.pairs["en-"+target] != nil:
		route = []string{source + "-en", "en-" + target}
	default:
		return nil, ErrPair
	}

	engine, err := b.keep(ctx, c, c.engine, filepath.Join("engine", c.engine.Version, "bergamot-translator.wasm"))
	if err != nil {
		return nil, err
	}
	var models []model
	for _, pair := range route {
		files := c.pairs[pair]
		m := model{Files: map[string]string{}}
		m.From, m.To = splitPair(pair)
		for kind, r := range files {
			kept, err := b.keep(ctx, c, r, filepath.Join("models", pair, r.Architecture+"-"+r.Version, kind))
			if err != nil {
				return nil, err
			}
			m.Files[kind] = kept
		}
		models = append(models, m)
	}

	// Bergamot moves the spaces around an empty element ("you  <x></x>for"),
	// so a placeholder is given its number to hold; DeepL, given one with
	// something in it, puts it in quotation marks, so pieces leaves them
	// empty.
	filled := make([]string, len(texts))
	for i, text := range texts {
		filled[i] = emptyPlaceholder.ReplaceAllString(text, `<x i="$1">$1</x>`)
	}
	texts = filled

	var h *helper
	select {
	case h = <-b.helpers:
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %v", ErrBusy, ctx.Err())
	}
	defer func() { b.helpers <- h }()
	return h.translate(engine, models, texts)
}

// keep is where a file is kept, fetching it first when it is not: checked
// against its hash, unpacked, and checked again.
func (b *Bergamot) keep(ctx context.Context, c *catalogue, r record, name string) (string, error) {
	// Under BERGAMOT_DIR and nowhere else, whatever the catalogue named: no
	// name that climbs ("..") or starts at the root, then the absolute path,
	// and whether it begins with the directory's.
	if strings.Contains(name, "..") || !filepath.IsLocal(name) {
		return "", fmt.Errorf("%w: %q is not a name to keep", ErrDown, name)
	}
	root, err := filepath.Abs(b.settings.Dir)
	if err != nil {
		return "", err
	}
	file, err := filepath.Abs(filepath.Join(root, name))
	if err != nil || !strings.HasPrefix(file, root+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q is not a name to keep", ErrDown, name)
	}
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}

	lock, _ := b.fetching.LoadOrStore(file, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}

	address, err := attachment(c.attachments, r.Attachment.Location)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %v", ErrDown, r.Name, err)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return "", err
	}

	started := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", err
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDown, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: %s answered %d", ErrDown, r.Name, resp.StatusCode)
	}

	// The packed file to disk, hashed on the way; nothing held whole in
	// memory.
	packed, err := os.CreateTemp(filepath.Dir(file), ".packed-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(packed.Name())
	defer packed.Close()
	packedHash := sha256.New()
	n, err := io.Copy(io.MultiWriter(packed, packedHash), io.LimitReader(resp.Body, mostPacked+1))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDown, err)
	}
	if n > mostPacked {
		return "", fmt.Errorf("%w: %s is larger than %d MB", ErrDown, r.Name, mostPacked>>20)
	}
	if !sumIs(packedHash.Sum(nil), r.Attachment.Hash) {
		return "", fmt.Errorf("%w: %s is not what Mozilla lists", ErrDown, r.Name)
	}
	if _, err := packed.Seek(0, io.SeekStart); err != nil {
		return "", err
	}

	// Unpacked beside where it is kept, hashed again, then put in place.
	decoder, err := zstd.NewReader(packed, zstd.WithDecoderMaxMemory(mostUnpacked))
	if err != nil {
		return "", err
	}
	defer decoder.Close()
	partial, err := os.CreateTemp(filepath.Dir(file), ".unpacked-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(partial.Name())
	defer partial.Close()
	unpackedHash := sha256.New()
	size, err := io.Copy(io.MultiWriter(partial, unpackedHash), io.LimitReader(decoder, mostUnpacked+1))
	if err != nil {
		return "", fmt.Errorf("%w: %s: %v", ErrDown, r.Name, err)
	}
	if size > mostUnpacked {
		return "", fmt.Errorf("%w: %s unpacks to more than %d MB", ErrDown, r.Name, mostUnpacked>>20)
	}
	if r.DecompressedHash != "" && !sumIs(unpackedHash.Sum(nil), r.DecompressedHash) {
		return "", fmt.Errorf("%w: %s, unpacked, is not what Mozilla lists", ErrDown, r.Name)
	}
	if err := partial.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(partial.Name(), 0o640); err != nil {
		return "", err
	}
	if err := os.Rename(partial.Name(), file); err != nil {
		return "", err
	}
	log.Printf("translation: kept %s (%d MB) in %s", name, size>>20, time.Since(started).Round(time.Millisecond))
	return file, nil
}

// allowedBase is the attachments' address Remote Settings names, when it
// may be used: over HTTPS, or over HTTP only where BERGAMOT_MODELS_URL is
// itself HTTP, a mirror the operator chose.
func (b *Bergamot) allowedBase(base string) (string, bool) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !strings.HasPrefix(b.settings.Server, "http://") {
			return "", false
		}
	default:
		return "", false
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u.String(), true
}

// attachment is a file's address: its location, a path under the
// attachments' address and nowhere else.
func attachment(base, location string) (string, error) {
	if location == "" || strings.HasPrefix(location, "/") || strings.Contains(location, "\\") ||
		strings.Contains(location, "://") || strings.Contains(location, "?") || strings.Contains(location, "#") {
		return "", errors.New("a location that is not a path")
	}
	for _, part := range strings.Split(location, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("a location that is not a path")
		}
	}
	b, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	return b.JoinPath(location).String(), nil
}

func sumIs(sum []byte, want string) bool {
	return hex.EncodeToString(sum) == strings.ToLower(want)
}

func (b *Bergamot) getJSON(ctx context.Context, address string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDown, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s answered %d", ErrDown, address, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(into); err != nil {
		return fmt.Errorf("%w: %v", ErrDown, err)
	}
	return nil
}

// letGo stops the helpers nobody has used for a while, which gives their
// memory back.
func (b *Bergamot) letGo() {
	for range time.Tick(time.Minute) {
		for i := 0; i < cap(b.helpers); i++ {
			select {
			case h := <-b.helpers:
				if h.running() && time.Since(h.used) > helperIdle {
					log.Println("translation: Bergamot unused a while; stopped, its memory given back")
					h.stop()
				}
				b.helpers <- h
			default:
			}
		}
	}
}

// helper is one Node helper. Only whoever has taken it from the channel uses
// it.
type helper struct {
	bergamot *Bergamot
	cmd      *exec.Cmd
	in       io.WriteCloser
	out      *bufio.Reader
	engine   string
	next     int
	used     time.Time
}

func (h *helper) running() bool { return h.cmd != nil }

func (h *helper) start(engine string) error {
	cmd := exec.Command(h.bergamot.settings.Node, h.bergamot.settings.Helper, engine)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%w: the helper did not start: %v", ErrDown, err)
	}
	h.cmd, h.in, h.out, h.engine = cmd, in, bufio.NewReaderSize(out, 1<<20), engine

	// It says when the engine is ready.
	var ready struct {
		Ready bool `json:"ready"`
	}
	if err := h.read(&ready); err != nil || !ready.Ready {
		h.stop()
		return fmt.Errorf("%w: the helper did not start: %v", ErrDown, err)
	}
	return nil
}

func (h *helper) stop() {
	if h.cmd == nil {
		return
	}
	h.in.Close()
	done := make(chan struct{})
	go func() { h.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		h.cmd.Process.Kill()
		<-done
	}
	h.cmd = nil
}

// read reads one line of the helper's, within helperTimeout; past it, the
// helper is stopped.
func (h *helper) read(into any) error {
	type line struct {
		data []byte
		err  error
	}
	got := make(chan line, 1)
	go func() {
		data, err := h.out.ReadBytes('\n')
		got <- line{data, err}
	}()
	select {
	case l := <-got:
		if l.err != nil {
			return l.err
		}
		return json.Unmarshal(l.data, into)
	case <-time.After(helperTimeout):
		h.cmd.Process.Kill()
		return errors.New("the helper took too long")
	}
}

func (h *helper) translate(engine string, models []model, texts []string) ([]string, error) {
	h.used = time.Now()
	if h.running() && h.engine != engine {
		h.stop() // a newer engine
	}
	if !h.running() {
		if err := h.start(engine); err != nil {
			return nil, err
		}
	}

	h.next++
	request, err := json.Marshal(map[string]any{"id": h.next, "models": models, "texts": texts})
	if err != nil {
		return nil, err
	}
	var reply struct {
		ID    int      `json:"id"`
		Texts []string `json:"texts"`
		RSS   int      `json:"rss"`
		Error string   `json:"error"`
	}
	if _, err := h.in.Write(append(request, '\n')); err != nil {
		h.stop()
		return nil, fmt.Errorf("%w: %v", ErrDown, err)
	}
	if err := h.read(&reply); err != nil || reply.ID != h.next {
		h.stop()
		return nil, fmt.Errorf("%w: the helper: %v", ErrDown, err)
	}
	if reply.RSS > helperMostMB {
		log.Printf("translation: Bergamot holds %d MB; started again", reply.RSS)
		h.stop()
	}
	if reply.Error != "" {
		return nil, fmt.Errorf("%w: %s", ErrDown, reply.Error)
	}
	return reply.Texts, nil
}
