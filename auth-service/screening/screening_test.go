package screening

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"auth/data/repositories"
)

type fakeRules struct {
	domains   []*repositories.SignupEmailDomain
	addresses []*repositories.SignupAddressRule
}

func (f *fakeRules) Domains() ([]*repositories.SignupEmailDomain, error) { return f.domains, nil }
func (f *fakeRules) Addresses() ([]*repositories.SignupAddressRule, error) {
	return f.addresses, nil
}

// A DNS of a few names: their MX, and their own addresses.
type fakeDNS struct {
	mx      map[string][]string
	address map[string]bool
	away    bool
}

func notFound(name string) error { return &net.DNSError{Name: name, IsNotFound: true} }

func (f *fakeDNS) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	if f.away {
		return nil, &net.DNSError{Name: name, IsTimeout: true}
	}
	hosts, ok := f.mx[name]
	if !ok {
		return nil, notFound(name)
	}
	var out []*net.MX
	for _, h := range hosts {
		out = append(out, &net.MX{Host: h + ".", Pref: 10})
	}
	return out, nil
}

func (f *fakeDNS) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if f.address[host] {
		return []netip.Addr{netip.MustParseAddr("192.0.2.1")}, nil
	}
	return nil, notFound(host)
}

func world() (*fakeRules, *fakeDNS, *Screener) {
	rules := &fakeRules{
		domains: []*repositories.SignupEmailDomain{
			{Domain: "spam.example", Action: repositories.SignupRuleRefuse},
			{Domain: "unsure.example", Action: repositories.SignupRuleApproval},
		},
		addresses: []*repositories.SignupAddressRule{
			{CIDR: "203.0.113.0/24", Action: repositories.SignupRuleRefuse},
			{CIDR: "198.51.100.7/32", Action: repositories.SignupRuleApproval},
			{CIDR: "2001:db8::/32", Action: repositories.SignupRuleRefuse},
		},
	}
	dns := &fakeDNS{
		mx: map[string][]string{
			"tycho.example":    {"mx.tycho.example"},
			"unsure.example":   {"mx.unsure.example"},
			"newname.example":  {"mx1.spam.example"},
			"newthrow.example": {"mail.mailinator.com"},
			"nomail.example":   {""},
		},
		address: map[string]bool{"ceres.example": true},
	}
	return rules, dns, New(rules, dns)
}

func TestScreening(t *testing.T) {
	_, _, s := world()
	for _, c := range []struct {
		email, ip string
		want      Result
	}{
		{"naomi@tycho.example", "192.0.2.9", Result{Allow, ""}},
		// Mail at the domain's own address, with no MX.
		{"amos@ceres.example", "192.0.2.9", Result{Allow, ""}},
		{"jim@spam.example", "192.0.2.9", Result{Refuse, ReasonDomain}},
		{"jim@Mail.SPAM.example", "192.0.2.9", Result{Refuse, ReasonDomain}},
		{"jim@unsure.example", "192.0.2.9", Result{Approval, ReasonDomain}},
		// Shipped.
		{"jim@mailinator.com", "192.0.2.9", Result{Refuse, ReasonDomain}},
		// Mail that goes to a refused domain's servers.
		{"jim@newname.example", "192.0.2.9", Result{Refuse, ReasonDomain}},
		{"jim@newthrow.example", "192.0.2.9", Result{Refuse, ReasonDomain}},
		// No mail at all.
		{"jim@nowhere.example", "192.0.2.9", Result{Refuse, ReasonUnreachable}},
		{"jim@nomail.example", "192.0.2.9", Result{Refuse, ReasonUnreachable}},
		{"no-at-sign", "192.0.2.9", Result{Refuse, ReasonUnreachable}},
		// Addresses.
		{"naomi@tycho.example", "203.0.113.44", Result{Refuse, ReasonAddress}},
		{"naomi@tycho.example", "::ffff:203.0.113.44", Result{Refuse, ReasonAddress}},
		{"naomi@tycho.example", "2001:db8::1", Result{Refuse, ReasonAddress}},
		{"naomi@tycho.example", "198.51.100.7", Result{Approval, ReasonAddress}},
		{"naomi@tycho.example", "198.51.100.8", Result{Allow, ""}},
		// The strictest wins.
		{"jim@spam.example", "198.51.100.7", Result{Refuse, ReasonDomain}},
	} {
		if got := s.Screen(c.email, c.ip); got != c.want {
			t.Errorf("%s from %s: %+v, want %+v", c.email, c.ip, got, c.want)
		}
	}
}

// Nobody is turned away for a DNS server that is away.
func TestDNSAwayIsNotHeldAgainstASignup(t *testing.T) {
	_, dns, s := world()
	dns.away = true
	if got := s.Screen("naomi@nowhere.example", "192.0.2.9"); got.Verdict != Allow {
		t.Errorf("%+v", got)
	}
	// The rules still hold.
	if got := s.Screen("jim@spam.example", "192.0.2.9"); got.Verdict != Refuse {
		t.Errorf("%+v", got)
	}
}

// A rule changed is read again once forgotten; one that ended is not read.
func TestRulesReadAgain(t *testing.T) {
	rules, _, s := world()
	if s.Screen("naomi@tycho.example", "192.0.2.9").Verdict != Allow {
		t.Fatal("refused before the rule")
	}
	rules.domains = append(rules.domains, &repositories.SignupEmailDomain{Domain: "tycho.example", Action: repositories.SignupRuleRefuse})
	s.Forget()
	if s.Screen("naomi@tycho.example", "192.0.2.9").Verdict != Refuse {
		t.Error("the new rule was not read")
	}
}

func TestParseAddress(t *testing.T) {
	for text, want := range map[string]string{
		"203.0.113.7":      "203.0.113.7/32",
		"203.0.113.77/24":  "203.0.113.0/24",
		"2001:db8::1":      "2001:db8::1/128",
		"::ffff:192.0.2.1": "192.0.2.1/32",
	} {
		got, err := ParseAddress(text)
		if err != nil || got.String() != want {
			t.Errorf("%s: %v %v", text, got, err)
		}
	}
	for _, bad := range []string{"", "nope", "203.0.113.0/40"} {
		if _, err := ParseAddress(bad); err == nil {
			t.Errorf("%q read", bad)
		}
	}
}

func TestShippedHasNoMajorProvider(t *testing.T) {
	list := Shipped()
	if len(list) < 1000 || !list["mailinator.com"] {
		t.Fatalf("%d", len(list))
	}
	for _, provider := range []string{"gmail.com", "outlook.com", "yahoo.com", "proton.me", "icloud.com"} {
		if list[provider] {
			t.Errorf("%s is on the shipped list", provider)
		}
	}
}

