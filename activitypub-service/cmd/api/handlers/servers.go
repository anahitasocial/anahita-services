package handlers

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"activitypub/data/repositories"

	"anahita-libs/servicecalls"
)

// What another ActivityPub server says of itself (anahita-web roadmap row
// 123, phase 2): whether it keeps messages encrypted, as Anahita does,
// which its NodeInfo says in `metadata.messages.encryptedAtRest`. The web
// app draws the messages of people from such a server as this server's.
// Read by this service, never by a reader's browser, which would tell that
// server who reads; read again each week.

const (
	// How long what a server said is believed, and how soon one that could
	// not be read is asked again.
	serverCheckedFor = 7 * 24 * time.Hour
	serverRetryAfter = time.Hour
	// The most people asked about at once: a page of chats, 10 in each.
	sealedPeopleMax = 500
)

// checking is the servers being read now, so that a page of chats with
// many people from one server reads it once.
var checking sync.Map

// internalSealedPeople answers which of some people on other servers are on
// a server that keeps messages encrypted. A server not read yet, or not
// for a week, is read after answering: until then its people are not.
func (h *Handlers) internalSealedPeople(w http.ResponseWriter, r *http.Request) {
	ids := []int64{}
	for _, each := range strings.Split(r.URL.Query().Get("people"), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(each), 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) > sealedPeopleMax {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "too_many")
		return
	}
	answer := servicecalls.Federating{People: []int64{}}
	if h.Servers == nil || len(ids) == 0 {
		servicecalls.AnswerJSON(w, answer)
		return
	}

	domainOf := map[int64]string{}
	domains := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		kept, err := h.Actors.ReadByNode(id)
		if err != nil {
			log.Println("sealed people:", err)
			servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
			return
		}
		if kept == nil {
			continue
		}
		domain := hostOf(kept.URI)
		if domain == "" {
			continue
		}
		domainOf[id] = domain
		if !seen[domain] {
			seen[domain] = true
			domains = append(domains, domain)
		}
	}
	servers, err := h.Servers.Read(domains)
	if err != nil {
		log.Println("sealed people:", err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	now := time.Now()
	for _, domain := range domains {
		if server := servers[domain]; server == nil || now.After(server.NextCheckAt) {
			h.checkServer(domain)
		}
	}
	// Read again: a server read at once, in tests, counts already.
	if servers, err = h.Servers.Read(domains); err != nil {
		log.Println("sealed people:", err)
	}
	for _, id := range ids {
		if server := servers[domainOf[id]]; server != nil && server.EncryptedAtRest {
			answer.People = append(answer.People, id)
		}
	}
	servicecalls.AnswerJSON(w, answer)
}

// checkServer reads what a server says of itself, later, once however
// often it is asked meanwhile, and keeps it.
func (h *Handlers) checkServer(domain string) {
	if _, already := checking.LoadOrStore(domain, true); already {
		return
	}
	h.later(func() {
		defer checking.Delete(domain)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sealed, err := h.encryptedAtRest(ctx, domain)
		next := time.Now().Add(serverCheckedFor)
		if err != nil {
			log.Printf("NodeInfo of %s: %v", domain, err)
			next = time.Now().Add(serverRetryAfter)
		}
		if err := h.Servers.Add(&repositories.Server{Domain: domain, EncryptedAtRest: sealed, NextCheckAt: next}); err != nil {
			log.Printf("NodeInfo of %s: %v", domain, err)
		}
	})
}

// encryptedAtRest reads a server's NodeInfo, the newest version it links
// to, for whether it says it keeps messages encrypted.
func (h *Handlers) encryptedAtRest(ctx context.Context, domain string) (bool, error) {
	if h.Blocks != nil && h.Blocks.IsBlocked(domain) {
		return false, nil
	}
	var links struct {
		Links []struct {
			Rel  string `json:"rel"`
			Href string `json:"href"`
		} `json:"links"`
	}
	if _, err := h.Fetcher.JSON(ctx, "https://"+domain+"/.well-known/nodeinfo", &links); err != nil {
		return false, err
	}
	best, href := "", ""
	for _, link := range links.Links {
		version, ok := strings.CutPrefix(link.Rel, "http://nodeinfo.diaspora.software/ns/schema/")
		parsed, err := url.Parse(link.Href)
		if !ok || err != nil || parsed.Scheme != "https" || version <= best {
			continue
		}
		best, href = version, link.Href
	}
	if href == "" {
		return false, nil
	}
	var info struct {
		Metadata struct {
			Messages struct {
				EncryptedAtRest bool `json:"encryptedAtRest"`
			} `json:"messages"`
		} `json:"metadata"`
	}
	if _, err := h.Fetcher.JSON(ctx, href, &info); err != nil {
		return false, err
	}
	return info.Metadata.Messages.EncryptedAtRest, nil
}
