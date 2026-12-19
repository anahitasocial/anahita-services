package shell

import (
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"anahita-libs/policy"

	"webshell/shell/cards"
)

// Signer gives the address a stored picture can be read from for a while.
type Signer interface {
	Sign(key string) (string, error)
}

// How long what a page says of itself is kept before it is read again.
// Long enough that a post everybody is linking to is read once, short
// enough that one made private stops being described.
const keptFor = time.Minute

// How many pages are kept at once.
const keptPages = 2000

// Server sends the web app: its files as they are, and index.html, with
// the page's own tags in it, for every other address.
type Server struct {
	Template *Template
	Reader   Reader
	Signer   Signer
	// The folder the build is in.
	Dir string
	// "https://www.example.org", or "" to use the address asked for.
	PublicURL string
	// "https://api.example.org": where what other servers look for under
	// /.well-known is answered. "" to answer for none of it.
	APIURL string
	// What asks the API those; nil for one that follows no redirect.
	API *http.Client
	// Draws and keeps profiles' link cards (roadmap row 172 of
	// anahita-web); nil, and a profile is shown by its photo alone.
	Cards *cards.Maker

	mu   sync.Mutex
	kept map[string]keptSubject
	// RSS feeds, kept as written (rss.go).
	keptFeeds map[string]keptFeed
	now       func() time.Time
}

type keptSubject struct {
	subject *Subject
	until   time.Time
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	clean := path.Clean("/" + r.URL.Path)

	if wellKnown[clean] {
		s.wellKnown(w, r, clean)
		return
	}

	if strings.HasSuffix(clean, feedSuffix) {
		s.feed(w, r, clean)
		return
	}

	if strings.HasPrefix(clean, ImagePath) {
		s.image(w, r, strings.TrimPrefix(clean, ImagePath))
		return
	}
	// The shell's own addresses are not pages of the app.
	if clean == "/_shell" || strings.HasPrefix(clean, "/_shell/") {
		http.NotFound(w, r)
		return
	}
	if s.file(w, r, clean) {
		return
	}

	s.page(w, r, clean)
}

// What another server asks of a site's own host to find things out about
// it, and which the API answers.
//
// Somebody here is known elsewhere as ana@example.org, so a server that
// wants to find her asks example.org, the host the web app is on, where
// she is. This shell is what answers on that host, and it knows nothing of
// people. The API does; so the question is asked of it, as asked, and its
// answer given here. A redirect would be allowed (RFC 7033, 4.2), but not
// every server follows one (roadmap row 73: Pixelfed's groups do not), so
// the answer comes from the host that was asked.
var wellKnown = map[string]bool{
	"/.well-known/webfinger": true,
	"/.well-known/host-meta": true,
	"/.well-known/nodeinfo":  true,
}

// How long the API is waited for, and the most of its answer that is sent
// on: an answer to any of these is a few hundred bytes.
const (
	wellKnownWait = 10 * time.Second
	wellKnownMost = 1 << 20
)

// What of the API's answer is said again here.
var wellKnownHeaders = []string{"Content-Type", "Cache-Control", "Vary", "Location"}

func (s *Server) wellKnown(w http.ResponseWriter, r *http.Request, clean string) {
	if s.APIURL == "" {
		http.NotFound(w, r)
		return
	}

	to := s.APIURL + clean
	if r.URL.RawQuery != "" {
		to += "?" + r.URL.RawQuery
	}

	ctx, cancel := context.WithTimeout(r.Context(), wellKnownWait)
	defer cancel()
	ask, err := http.NewRequestWithContext(ctx, r.Method, to, nil)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if accept := r.Header.Get("Accept"); accept != "" {
		ask.Header.Set("Accept", accept)
	}

	answer, err := s.apiClient().Do(ask)
	if err != nil {
		log.Printf("web shell: %s: %v", clean, err)
		http.Error(w, "the API did not answer", http.StatusBadGateway)
		return
	}
	defer answer.Body.Close()

	for _, name := range wellKnownHeaders {
		if value := answer.Header.Get(name); value != "" {
			w.Header().Set(name, value)
		}
	}
	// Any site may ask, from a page in a browser too.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(answer.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, io.LimitReader(answer.Body, wellKnownMost))
	}
}

// apiClient asks the API what other servers ask this host. A redirect the
// API answers with is passed on as it is, not followed here.
func (s *Server) apiClient() *http.Client {
	if s.API != nil {
		return s.API
	}
	return askTheAPI
}

var askTheAPI = &http.Client{
	Timeout: wellKnownWait,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// file sends one of the build's own files, and says whether there was one.
func (s *Server) file(w http.ResponseWriter, r *http.Request, clean string) bool {
	if clean == "/" || clean == "/index.html" || s.Dir == "" {
		return false
	}

	// Cleaned above, so it cannot climb out of the folder.
	name := filepath.Join(s.Dir, filepath.FromSlash(clean))
	info, err := os.Stat(name)
	if err != nil || info.IsDir() {
		// A file that is asked for by name and is not there is not a page
		// of the app: a missing script answered with index.html is run as
		// a script and fails in a way nobody can read.
		if strings.HasPrefix(clean, "/static/") {
			http.NotFound(w, r)
			return true
		}
		return false
	}

	if strings.HasPrefix(clean, "/static/") {
		// Named by what is in them: a changed file has another name.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		if sendCompressed(w, r, name) {
			return true
		}
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	http.ServeFile(w, r, name)
	return true
}

func (s *Server) page(w http.ResponseWriter, r *http.Request, clean string) {
	tags := Tags{Type: "website"}
	base := s.base(r)
	address := clean

	if subject := s.subject(clean); subject != nil {
		tags = subject.Tags
		// A directory page's line names the server (pagecards.go).
		tags.Description = strings.ReplaceAll(tags.Description, siteMark, s.siteName())
		if subject.Path != "" {
			// A profile's own address, however it was reached.
			address = subject.Path
		}
		hasCard := subject.Card != nil && s.Cards != nil
		// A page's card, where its words can be drawn (roadmap row 227).
		page := pageCardFor(subject, s.siteName())
		hasPage := page != nil && s.Cards != nil
		if subject.ImageKey != "" || hasCard || hasPage {
			tags.Image = base + ImagePath + subject.ImageName
		}
		if hasPage {
			tags.LargeImage = true
			tags.ImageAlt = page.Title
		}
		if hasCard {
			// The card is the wide shape link cards are shown in, and says
			// whose it is by the handle on it.
			tags.LargeImage = true
			tags.ImageAlt = subject.Card.Handle
		}
		if subject.FeedPath != "" {
			tags.Feed, tags.FeedTitle = base+subject.FeedPath, subject.Tags.Title
		}
		if subject.APIImage != "" && s.APIURL != "" {
			tags.Image = s.APIURL + subject.APIImage
			// The card is the wide shape link cards are shown in.
			tags.LargeImage = true
		}
	}
	if tags.Image == "" {
		tags.Image = base + "/statics/media/ogimage.jpg"
		tags.ImageAlt = ""
		tags.LargeImage = true
	}
	tags.URL = base + address

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// The same as the tag, for a search engine that reads only the header.
	if tags.NoIndex {
		w.Header().Set("X-Robots-Tag", "noindex")
	}
	// Never kept long: a new build has to be picked up at once, and what a
	// page says of itself follows who may see it.
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = w.Write([]byte(s.Template.Render(tags)))
}

// image sends whoever asks to a page's picture. The address asked for is
// the same for as long as the page is public; where it leads is signed
// afresh each time.
func (s *Server) image(w http.ResponseWriter, r *http.Request, name string) {
	if policy.MembersOnly() || s.Reader == nil || s.Signer == nil {
		http.NotFound(w, r)
		return
	}

	subject := ResolveImage(s.Reader, name)
	if subject == nil {
		http.NotFound(w, r)
		return
	}
	key := subject.ImageKey
	// A page's card, drawn the first time it is asked for (roadmap row
	// 227); where it cannot be, the server's own.
	if page := pageCardFor(subject, s.siteName()); page != nil && s.Cards != nil {
		if card, err := s.Cards.EnsurePage(subject.CardFolder, *page); err == nil {
			key = card
		} else {
			log.Printf("the card of %s: %v", name, err)
		}
	}
	if subject.Page != nil && key == "" {
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.Redirect(w, r, "/statics/media/ogimage.jpg", http.StatusFound)
		return
	}
	// A profile's card, drawn the first time it is asked for; where it
	// cannot be, its photo.
	if subject.Card != nil && s.Cards != nil {
		if card, err := s.Cards.Ensure(subject.CardFolder, *subject.Card); err == nil {
			key = card
		} else {
			log.Printf("the card of %s: %v", name, err)
		}
	}
	if key == "" {
		http.NotFound(w, r)
		return
	}

	address, err := s.Signer.Sign(key)
	if err != nil || address == "" {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=300")
	http.Redirect(w, r, address, http.StatusFound)
}

// subject is what the page at a path is about, read at most once a minute.
func (s *Server) subject(clean string) *Subject {
	// A site for members describes none of its pages to anybody else.
	if policy.MembersOnly() || s.Reader == nil {
		return nil
	}

	now := time.Now
	if s.now != nil {
		now = s.now
	}

	s.mu.Lock()
	if found, ok := s.kept[clean]; ok && now().Before(found.until) {
		s.mu.Unlock()
		return found.subject
	}
	s.mu.Unlock()

	subject := Resolve(s.Reader, clean)

	s.mu.Lock()
	if s.kept == nil || len(s.kept) >= keptPages {
		s.kept = map[string]keptSubject{}
	}
	s.kept[clean] = keptSubject{subject: subject, until: now().Add(keptFor)}
	s.mu.Unlock()

	return subject
}

// base is the address of the site: the one it was told, or the one the
// request came to.
func (s *Server) base(r *http.Request) string {
	if s.PublicURL != "" {
		return s.PublicURL
	}

	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// siteName is the server's name, as its page's title gives it.
func (s *Server) siteName() string {
	if s.Template == nil {
		return ""
	}
	return s.Template.SiteName
}
