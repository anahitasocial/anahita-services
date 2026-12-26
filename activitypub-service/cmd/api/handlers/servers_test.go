package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"activitypub/data/repositories"

	"anahita-libs/servicecalls"
)

// fakeServers is the table of what other servers say of themselves.
type fakeServers struct {
	kept map[string]*repositories.Server
}

func (f *fakeServers) Read(domains []string) (map[string]*repositories.Server, error) {
	found := map[string]*repositories.Server{}
	for _, domain := range domains {
		if server, ok := f.kept[domain]; ok {
			found[domain] = server
		}
	}
	return found, nil
}

func (f *fakeServers) Add(server *repositories.Server) error {
	f.kept[server.Domain] = server
	return nil
}

func (w *messagesWorld) sealedPeople(ids string) string {
	rec := httptest.NewRecorder()
	w.h.InternalRoutes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, servicecalls.SealedPeoplePath+"?people="+ids, nil))
	return strings.TrimSpace(rec.Body.String())
}

const nodeInfoLinks = `{"links":[` +
	`{"rel":"http://nodeinfo.diaspora.software/ns/schema/2.0","href":"https://mastodon.example/nodeinfo/2.0"},` +
	`{"rel":"http://nodeinfo.diaspora.software/ns/schema/2.1","href":"https://mastodon.example/nodeinfo/2.1"}]}`

// THE RULE THIS GUARDS: somebody's messages are drawn as this server's only
// when their own server says, in its NodeInfo, that it keeps messages
// encrypted; read by this service, once, its newest version, and believed
// for a week.
func TestPeopleOnAServerThatKeepsMessagesEncrypted(t *testing.T) {
	w := newMessagesWorld()
	servers := &fakeServers{kept: map[string]*repositories.Server{}}
	w.h.Servers = servers
	w.fromAlice(follow())
	alice := w.alice()
	id := func() string { return itoa(alice) }

	// A server that says nothing of it: not.
	w.fetcher.pages = map[string]string{
		"https://mastodon.example/.well-known/nodeinfo": nodeInfoLinks,
		"https://mastodon.example/nodeinfo/2.1":         `{"software":{"name":"mastodon"},"metadata":{}}`,
	}
	if got := w.sealedPeople(id()); got != `{"people":[]}` {
		t.Fatalf("%s", got)
	}
	if server := servers.kept["mastodon.example"]; server == nil || server.EncryptedAtRest {
		t.Fatalf("kept %+v", server)
	}

	// Saying so later is not read again within the week.
	w.fetcher.pages["https://mastodon.example/nodeinfo/2.1"] = `{"metadata":{"messages":{"encryptedAtRest":true}}}`
	if got := w.sealedPeople(id()); got != `{"people":[]}` {
		t.Fatalf("within the week: %s", got)
	}

	// Once the week is out, it is, the newest version and not 2.0.
	servers.kept["mastodon.example"].NextCheckAt = servers.kept["mastodon.example"].NextCheckAt.AddDate(0, 0, -8)
	w.fetcher.asked = nil
	if got := w.sealedPeople(id()); got != `{"people":[`+id()+`]}` {
		t.Fatalf("%s", got)
	}
	for _, asked := range w.fetcher.asked {
		if strings.HasSuffix(asked, "/2.0") {
			t.Errorf("read %s", asked)
		}
	}

	// Somebody here, or nobody known, is nobody's.
	if got := w.sealedPeople("7,999999"); got != `{"people":[]}` {
		t.Errorf("%s", got)
	}
}
