package federation

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Mastodon's own export: a heading, then each server with its severity.
func TestBlocklistAsMastodonWritesIt(t *testing.T) {
	list, err := ReadBlocklist([]byte("\xef\xbb\xbf#domain,#severity,#reject_media,#reject_reports,#public_comment,#obfuscate\n" +
		"spam.example,suspend,false,false,Spam,false\n" +
		"quiet.example,silence,false,false,Too loud,false\n" +
		"nothing.example,noop,true,false,,false\n" +
		"bad*.example,suspend,false,false,Hidden,true\n" +
		"\n" +
		"Worse.Example,,false,false,,false\n" +
		"spam.example,suspend,false,false,Twice,false\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []BlocklistEntry{
		{"spam.example", SeverityRefuse, "Spam"},
		{"quiet.example", SeverityLimit, "Too loud"},
		{"worse.example", SeverityRefuse, ""},
	}
	if !reflect.DeepEqual(list.Entries, want) {
		t.Errorf("entries %+v", list.Entries)
	}
	if !reflect.DeepEqual(list.Severity, []string{"nothing.example"}) {
		t.Errorf("severity %v", list.Severity)
	}
	if !reflect.DeepEqual(list.Unreadable, []string{"bad*.example"}) {
		t.Errorf("unreadable %v", list.Unreadable)
	}
}

// Columns where a heading puts them, without its #s.
func TestBlocklistColumnsByHeading(t *testing.T) {
	list, err := ReadBlocklist([]byte("severity,domain,public_comment\nsuspend,a.example,Why\nnoop,b.example,\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(list.Entries, []BlocklistEntry{{"a.example", SeverityRefuse, "Why"}}) || !reflect.DeepEqual(list.Severity, []string{"b.example"}) {
		t.Errorf("%+v", list)
	}
}

// One name a line, as addresses or handles too, with comments.
func TestBlocklistOneNameALine(t *testing.T) {
	list, err := ReadBlocklist([]byte("# a list\nspam.example\nhttps://bad.example/users/x\n@troll@worse.example\nnot a name\nlocalhost\n"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range list.Entries {
		names = append(names, entry.Domain)
	}
	if !reflect.DeepEqual(names, []string{"spam.example", "bad.example", "worse.example"}) {
		t.Errorf("refuse %v", names)
	}
	if !reflect.DeepEqual(list.Unreadable, []string{"not a name", "localhost"}) {
		t.Errorf("unreadable %v", list.Unreadable)
	}
}

func TestBlocklistRefusedWhole(t *testing.T) {
	for name, data := range map[string]string{
		"empty":     "",
		"blank":     "\n\n  \n",
		"too long":  strings.Repeat("a.example\n", BlocklistMaxLines+1),
		"too large": strings.Repeat("x", BlocklistMaxBytes+1),
	} {
		want := map[string]error{"empty": ErrBlocklistEmpty, "blank": ErrBlocklistEmpty, "too long": ErrBlocklistTooLong, "too large": ErrBlocklistTooLarge}[name]
		if _, err := ReadBlocklist([]byte(data)); !errors.Is(err, want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What is written is read back the same.
func TestBlocklistWrittenIsReadBack(t *testing.T) {
	var out bytes.Buffer
	blocks := []*DomainBlock{
		{Domain: "a.example", Severity: SeverityRefuse, Reason: "Spam, and worse"},
		{Domain: "b.example", Severity: SeverityLimit},
	}
	if err := WriteBlocklist(&out, blocks); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "#domain,#severity,#reject_media,#reject_reports,#public_comment,#obfuscate\n") {
		t.Errorf("%s", out.String())
	}
	list, err := ReadBlocklist(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(list.Entries, []BlocklistEntry{{"a.example", SeverityRefuse, "Spam, and worse"}, {"b.example", SeverityLimit, ""}}) {
		t.Errorf("%+v", list.Entries)
	}
}
