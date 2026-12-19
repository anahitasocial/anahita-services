package federation

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"strings"
)

// A list of servers to refuse or limit, as communities share them and as Mastodon
// exports its own (docs/federation.md, "Refusing servers from a file";
// roadmap row 108 of anahita-web). Two shapes are read:
//
//	#domain,#severity,#reject_media,#reject_reports,#public_comment,#obfuscate
//	spam.example,suspend,false,false,Spam,false
//
// and one name a line, a first line `domain` taken as its heading.
// Mastodon's `suspend` is a refusal, `silence` a limit (roadmap row 210);
// `noop` has nothing like it here, and is left out.

// The most a file may hold.
const (
	BlocklistMaxBytes = 1 << 20
	BlocklistMaxLines = 10000
)

var (
	ErrBlocklistEmpty    = errors.New("file_empty")
	ErrBlocklistTooLarge = errors.New("file_too_large")
	ErrBlocklistTooLong  = errors.New("too_many_lines")
)

// Mastodon's severities: a refusal, the one a line with none is, and a
// limit.
const (
	blocklistSuspend = "suspend"
	blocklistSilence = "silence"
)

var domainShape = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)+$`)

// IsDomainName says whether a name, as CleanDomain leaves it, is a server's.
func IsDomainName(domain string) bool {
	return len(domain) <= 255 && domainShape.MatchString(domain)
}

// BlocklistEntry is a server a file asks to refuse or limit, and why, if
// it says.
type BlocklistEntry struct {
	Domain string
	// SeverityRefuse or SeverityLimit.
	Severity string
	Reason   string
}

// Blocklist is what a file holds: what it asks to refuse, and what is left
// out of it.
type Blocklist struct {
	// To refuse or limit, each once, in the file's order.
	Entries []BlocklistEntry
	// Left out for their severity, `noop` or one not known.
	Severity []string
	// Left out for not being a server's name: obfuscated with `*`, an
	// address with no name in it, or nothing at all.
	Unreadable []string
}

// ReadBlocklist reads a file in either shape. A blank line, and a line of
// a comment (`#` and no heading), is skipped.
func ReadBlocklist(data []byte) (*Blocklist, error) {
	if len(data) > BlocklistMaxBytes {
		return nil, ErrBlocklistTooLarge
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))

	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true

	list := &Blocklist{}
	seen := map[string]bool{}
	// Where each column is, once a heading says; the name is first until then.
	columns := map[string]int{"domain": 0}
	headed := false
	lines := 0

	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			// A line csv cannot read is not a name.
			continue
		}
		if len(record) == 0 || strings.TrimSpace(strings.Join(record, "")) == "" {
			continue
		}
		lines++
		if lines > BlocklistMaxLines {
			return nil, ErrBlocklistTooLong
		}

		// A heading names its columns, `domain` among them, in any order.
		if !headed && lines == 1 {
			named := map[string]int{}
			for i, name := range record {
				named[strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "#"))] = i
			}
			if _, ok := named["domain"]; ok {
				headed, columns = true, named
				continue
			}
		}
		if strings.HasPrefix(strings.TrimSpace(record[0]), "#") {
			continue
		}

		field := func(name string) string {
			i, ok := columns[name]
			if !ok || i >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[i])
		}

		typed := field("domain")
		domain := CleanDomain(typed)
		if !IsDomainName(domain) {
			if typed != "" {
				list.Unreadable = append(list.Unreadable, typed)
			}
			continue
		}
		if seen[domain] {
			continue
		}
		seen[domain] = true

		severity := SeverityRefuse
		switch strings.ToLower(field("severity")) {
		case "", blocklistSuspend:
		case blocklistSilence:
			severity = SeverityLimit
		default:
			list.Severity = append(list.Severity, domain)
			continue
		}
		list.Entries = append(list.Entries, BlocklistEntry{Domain: domain, Severity: severity, Reason: field("public_comment")})
	}

	if lines == 0 {
		return nil, ErrBlocklistEmpty
	}
	return list, nil
}

// WriteBlocklist writes the servers refused and limited as Mastodon's own
// export, so that a list made here can be shared, or taken to another
// server: a refused one `suspend`, a limited one `silence`, its reason as
// the public comment.
func WriteBlocklist(w io.Writer, blocks []*DomainBlock) error {
	out := csv.NewWriter(w)
	_ = out.Write([]string{"#domain", "#severity", "#reject_media", "#reject_reports", "#public_comment", "#obfuscate"})
	for _, block := range blocks {
		severity := blocklistSuspend
		if block.Severity == SeverityLimit {
			severity = blocklistSilence
		}
		_ = out.Write([]string{block.Domain, severity, "false", "false", block.Reason, "false"})
	}
	out.Flush()
	return out.Error()
}
