// Package screening says what becomes of a sign-up, by its email address
// and the address it comes from, before anything is made of it (roadmap
// row 190 of anahita-web; docs/registration.md, "Who may sign up").
//
// Four things are asked, and the strictest answer wins:
//
//  1. the administrators' email domains, each refused or sent to approval;
//  2. the throwaway domains shipped with Anahita (the open
//     disposable-email-domains list, public domain), refused;
//  3. whether the domain can receive mail at all, and whether its mail
//     goes to a domain asked about in 1 or 2: a throwaway service under a
//     new name still has its old mail servers;
//  4. the administrators' addresses and ranges, each refused or sent to
//     approval, until their end.
//
// A domain covers every name under it. When the domain's mail servers
// cannot be asked (a DNS server away), the sign-up is not held against
// it: a person is not turned away for somebody else's outage.
package screening

import (
	"bufio"
	"context"
	_ "embed"
	"errors"
	"log"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"auth/data/repositories"
)

// Verdict is what becomes of a sign-up.
type Verdict int

const (
	// Allow: as the server's registration mode says.
	Allow Verdict = iota
	// Approval: a request for an administrator to answer, even where the
	// server is open.
	Approval
	// Refuse: not taken.
	Refuse
)

// Why a sign-up is refused, or sent to approval: what the form says.
const (
	ReasonDomain      = "domain"      // the domain, or its mail servers, by a rule or the shipped list
	ReasonUnreachable = "unreachable" // the domain cannot receive mail
	ReasonAddress     = "address"     // the address it comes from
)

// Result is a verdict and why.
type Result struct {
	Verdict Verdict
	Reason  string
}

//go:embed disposable_email_domains.txt
var shippedList string

// Shipped is the throwaway domains shipped with Anahita, one a line.
func Shipped() map[string]bool {
	set := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(shippedList))
	for scanner.Scan() {
		line := strings.ToLower(strings.TrimSpace(scanner.Text()))
		if line != "" && !strings.HasPrefix(line, "#") {
			set[line] = true
		}
	}
	return set
}

// Rules is where the administrators' rules are read from.
type Rules interface {
	Domains() ([]*repositories.SignupEmailDomain, error)
	Addresses() ([]*repositories.SignupAddressRule, error)
}

// Resolver asks DNS: net.DefaultResolver, or a stand-in in tests.
type Resolver interface {
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// How long the rules are remembered, and how long DNS may take.
const (
	rulesRemembered = 30 * time.Second
	dnsTimeout      = 4 * time.Second
)

// Screener screens sign-ups.
type Screener struct {
	rules    Rules
	resolver Resolver
	shipped  map[string]bool

	mu        sync.Mutex
	domains   map[string]string
	addresses []addressRule
	readAt    time.Time
}

type addressRule struct {
	prefix netip.Prefix
	action string
}

// New is a screener of the administrators' rules and the shipped list,
// asking DNS with the resolver given; nil asks no DNS at all.
func New(rules Rules, resolver Resolver) *Screener {
	return &Screener{rules: rules, resolver: resolver, shipped: Shipped()}
}

// Forget makes the next sign-up read the rules again: after they change.
func (s *Screener) Forget() {
	s.mu.Lock()
	s.readAt = time.Time{}
	s.mu.Unlock()
}

// remembered is the rules, read again when stale. When they cannot be read
// the last known are kept.
func (s *Screener) remembered() (map[string]string, []addressRule) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.domains != nil && time.Since(s.readAt) < rulesRemembered {
		return s.domains, s.addresses
	}
	if s.domains == nil {
		s.domains = map[string]string{}
	}

	domains, err := s.rules.Domains()
	if err != nil {
		log.Println("screening: the email domains could not be read:", err)
		return s.domains, s.addresses
	}
	addresses, err := s.rules.Addresses()
	if err != nil {
		log.Println("screening: the address rules could not be read:", err)
		return s.domains, s.addresses
	}

	byDomain := map[string]string{}
	for _, d := range domains {
		byDomain[d.Domain] = d.Action
	}
	var byAddress []addressRule
	for _, r := range addresses {
		prefix, err := ParseAddress(r.CIDR)
		if err != nil {
			continue
		}
		byAddress = append(byAddress, addressRule{prefix: prefix, action: r.Action})
	}
	s.domains, s.addresses, s.readAt = byDomain, byAddress, time.Now()
	return s.domains, s.addresses
}

// Screen says what becomes of a sign-up with this email address, from this
// address.
func (s *Screener) Screen(email, ip string) Result {
	domains, addresses := s.remembered()

	result := Result{Verdict: Allow}
	stricter := func(verdict Verdict, reason string) {
		if verdict > result.Verdict {
			result = Result{Verdict: verdict, Reason: reason}
		}
	}

	if addr, err := netip.ParseAddr(strings.TrimSpace(ip)); err == nil {
		addr = addr.Unmap()
		for _, rule := range addresses {
			if rule.prefix.Contains(addr) {
				stricter(verdictOf(rule.action), ReasonAddress)
			}
		}
	}
	if result.Verdict == Refuse {
		return result
	}

	domain := DomainOf(email)
	if domain == "" {
		stricter(Refuse, ReasonUnreachable)
		return result
	}
	stricter(s.domainVerdict(domains, domain), ReasonDomain)
	if result.Verdict == Refuse || s.resolver == nil {
		return result
	}

	hosts, reachable := s.mailServers(domain)
	if !reachable {
		stricter(Refuse, ReasonUnreachable)
		return result
	}
	for _, host := range hosts {
		stricter(s.domainVerdict(domains, host), ReasonDomain)
	}
	return result
}

// domainVerdict is what the rules and the shipped list say of a name, or of
// any name it is under.
func (s *Screener) domainVerdict(domains map[string]string, name string) Verdict {
	verdict := Allow
	for _, each := range parentsOf(name) {
		if s.shipped[each] {
			return Refuse
		}
		if action, ok := domains[each]; ok && verdictOf(action) > verdict {
			verdict = verdictOf(action)
		}
	}
	return verdict
}

// mailServers is where a domain's mail goes, and whether it can receive
// any. A domain with no MX takes mail at its own address, when it has one
// (RFC 5321); one whose only MX is "." takes none (RFC 7505). When DNS
// cannot be asked, it is taken as reachable.
func (s *Screener) mailServers(domain string) ([]string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), dnsTimeout)
	defer cancel()

	records, err := s.resolver.LookupMX(ctx, domain)
	if err != nil && !isNotFound(err) {
		log.Printf("screening: the mail servers of %s could not be asked: %v", domain, err)
		return nil, true
	}

	var hosts []string
	for _, mx := range records {
		host := strings.ToLower(strings.TrimSuffix(mx.Host, "."))
		if host != "" {
			hosts = append(hosts, host)
		}
	}
	if len(records) > 0 && len(hosts) == 0 {
		// Null MX: this domain says it takes no mail.
		return nil, false
	}
	if len(hosts) > 0 {
		return hosts, true
	}

	addrs, err := s.resolver.LookupNetIP(ctx, "ip", domain)
	if err != nil && !isNotFound(err) {
		log.Printf("screening: the address of %s could not be asked: %v", domain, err)
		return nil, true
	}
	return nil, len(addrs) > 0
}

func isNotFound(err error) bool {
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr) && dnsErr.IsNotFound
}

func verdictOf(action string) Verdict {
	switch action {
	case repositories.SignupRuleRefuse:
		return Refuse
	case repositories.SignupRuleApproval:
		return Approval
	}
	return Allow
}

// DomainOf is the domain of an email address, lower case, or "".
func DomainOf(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return ""
	}
	return CleanDomain(email[at+1:])
}

// CleanDomain is a domain as it is kept and compared: lower case, with
// nothing around it.
func CleanDomain(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	domain = strings.TrimPrefix(domain, "@")
	return strings.Trim(domain, ".")
}

// parentsOf is a name and every name it is under, down to two labels:
// mail.spam.example, spam.example.
func parentsOf(name string) []string {
	out := []string{name}
	for strings.Count(name, ".") > 1 {
		_, name, _ = strings.Cut(name, ".")
		out = append(out, name)
	}
	return out
}

// ParseAddress reads an address or a range: 203.0.113.7 is one address,
// 203.0.113.0/24 a range. The range is kept as its first address.
func ParseAddress(text string) (netip.Prefix, error) {
	text = strings.TrimSpace(text)
	if strings.Contains(text, "/") {
		prefix, err := netip.ParsePrefix(text)
		if err != nil {
			return netip.Prefix{}, err
		}
		return prefix.Masked(), nil
	}
	addr, err := netip.ParseAddr(text)
	if err != nil {
		return netip.Prefix{}, err
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}
