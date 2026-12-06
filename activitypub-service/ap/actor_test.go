package ap

import (
	"encoding/json"
	"strings"
	"testing"

	"anahita-libs/data/entities"
)

// A profile always says its name and its summary, empty or not: Pixelfed
// takes a profile's Update only with both in it, and keeps what it knew
// otherwise.
func TestAProfileAlwaysSaysItsNameAndSummary(t *testing.T) {
	out, _ := json.Marshal(&Actor{ID: "https://api.example.org/ap/users/a", Type: "Person"})
	for _, said := range []string{`"name":""`, `"summary":""`} {
		if !strings.Contains(string(out), said) {
			t.Errorf("%s is not in %s", said, out)
		}
	}
}

// A verified domain goes out as a profile link Mastodon can tick: the link's
// text its address, in ASCII. A profile with none, or whose mark is off,
// has no link.
func TestAVerifiedDomainIsAProfileLink(t *testing.T) {
	node := &entities.AnahitaNode{}
	node.Verified, node.VerifiedDomain = true, "xn--bcher-kva.example"
	link := domainLink(node)
	want := `<a href="https://xn--bcher-kva.example" rel="me nofollow noopener noreferrer" target="_blank">https://xn--bcher-kva.example</a>`
	if link == nil || link.Type != "PropertyValue" || link.Name != "Website" || link.Value != want {
		t.Fatalf("link: %+v", link)
	}
	out, _ := json.Marshal(&Actor{Attachment: []ProfileLink{*link}})
	if !strings.Contains(string(out), `"attachment":[{"type":"PropertyValue"`) {
		t.Errorf("sent as %s", out)
	}

	node.Verified = false
	if link := domainLink(node); link != nil {
		t.Errorf("a mark that is off: %+v", link)
	}
	if link := domainLink(&entities.AnahitaNode{}); link != nil {
		t.Errorf("no domain: %+v", link)
	}
}
