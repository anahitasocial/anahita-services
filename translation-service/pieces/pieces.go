// Package pieces turns a post's words into what a translator is given, and
// its answer back into the post's own form.
//
// A post is kept as Markdown. A translator is given only its words: each
// paragraph, heading, list item or quoted line is one text, marked up with a
// few tags it keeps in place:
//
//	<b>…</b>          bold, **…** in the post (<strong> for __…__)
//	<i>…</i>          italic, *…* (<em> for _…_)
//	<a i="n">…</a>    a link's words; its address is kept here
//	<x i="n"></x>     something not to translate, kept here: an address, a
//	                  mention, a hashtag, code, a picture. A provider may
//	                  put something in it (Bergamot does); what is inside
//	                  is thrown away
//	<br>              a line break inside a paragraph
//
// What marks a line (a heading's #, a list's -, a quote's >), blank lines and
// code blocks are never sent, and are put back as they were. A text with no
// letters in it is not sent either.
//
// The same is done for every provider, so that a post reads the same
// whoever translated it (plans/translation.md, "A post's own words only").
package pieces

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Doc is one field of a post, taken apart: Texts is what is sent, and
// Rebuild puts the answer back together.
type Doc struct {
	// Texts are what a translator is given, in order. Some fields have none.
	Texts []string

	parts []part
	// kept is, for each text, what it set aside, by its i.
	kept [][]string
}

// part is a piece of the field as it is put back: kept as it was, or the
// translation of one text.
type part struct {
	literal string
	text    int // -1 for a literal
}

// Markdown takes a post's body apart.
func Markdown(body string) *Doc {
	d := &Doc{}
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	fenced := false
	var paragraph []string
	flush := func() {
		if len(paragraph) == 0 {
			return
		}
		d.paragraph(paragraph)
		paragraph = nil
	}

	for i, line := range lines {
		newline := "\n"
		if i == len(lines)-1 {
			newline = ""
		}

		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			flush()
			fenced = !fenced
			d.literal(line + newline)
			continue
		}
		if fenced || trimmed == "" || strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			flush()
			d.literal(line + newline)
			continue
		}

		paragraph = append(paragraph, line+newline)
	}
	flush()

	return d
}

// Plain takes apart a field that is not Markdown: a title, a picture's
// description. Addresses, mentions and hashtags in it are still kept aside.
func Plain(text string) *Doc {
	d := &Doc{}
	lead, words, trail := splitSpace(text)
	d.literal(lead)
	d.inline(words, false)
	d.literal(trail)
	return d
}

// What marks a line: a heading, a quote, an item of a list, or several of
// them ("> - ").
var linePrefix = regexp.MustCompile(`^\s*(?:(?:#{1,6}|>|[-*+]|\d{1,9}[.)])[ \t]+|>)*`)

// paragraph adds lines that run together. Where any of them is marked (a
// list, a heading), each line is a text of its own, and its mark is kept;
// otherwise the paragraph is one text, its line breaks <br>.
func (d *Doc) paragraph(lines []string) {
	marked := false
	for _, line := range lines {
		if linePrefix.FindString(line) != "" {
			marked = true
			break
		}
	}

	if marked {
		for _, line := range lines {
			prefix := linePrefix.FindString(line)
			d.literal(prefix)
			lead, words, trail := splitSpace(line[len(prefix):])
			d.literal(lead)
			d.inline(words, true)
			d.literal(trail)
		}
		return
	}

	joined := strings.Join(lines, "")
	lead, words, trail := splitSpace(joined)
	d.literal(lead)
	d.inline(words, true)
	d.literal(trail)
}

func (d *Doc) literal(s string) {
	if s == "" {
		return
	}
	if n := len(d.parts); n > 0 && d.parts[n-1].text < 0 {
		d.parts[n-1].literal += s
		return
	}
	d.parts = append(d.parts, part{literal: s, text: -1})
}

// The pieces of a line, the first that matches at each place:
//
//	code       `…`
//	image      ![…](…)
//	link       […](…)
//	autolink   <https://…>
//	url        https://…
//	mention    @name or @name@server
//	hashtag    #word
//	escape     \*
//	bold       **…** or __…__
//	italic     *…* or _…_
var inlinePattern = regexp.MustCompile(strings.Join([]string{
	"(?P<code>`+[^`]*`+)",
	`(?P<image>!\[[^\]]*\]\([^)\s]*\))`,
	`(?P<link>\[(?P<label>[^\]]+)\]\((?P<href>[^)\s]+)\))`,
	`(?P<autolink><https?://[^>\s]+>)`,
	`(?P<url>https?://[^\s<>]+)`,
	`(?P<mention>@[\p{L}\p{N}_][\p{L}\p{N}_.\-]*(?:@[\p{L}\p{N}.\-]+\.\p{L}{2,})?)`,
	`(?P<hashtag>#[\p{L}\p{N}_]+)`,
	`(?P<escape>\\[\\` + "`" + `*_{}\[\]()#+\-.!>~|])`,
	`(?P<bold>\*\*(?P<boldin>[^*\s](?:[^*]*[^*\s])?)\*\*|__(?P<boldin2>[^_\s](?:[^_]*[^_\s])?)__)`,
	`(?P<italic>\*(?P<italin>[^*\s](?:[^*]*[^*\s])?)\*|_(?P<italin2>[^_\s](?:[^_]*[^_\s])?)_)`,
}, "|"))

var groups = func() map[string]int {
	at := map[string]int{}
	for i, name := range inlinePattern.SubexpNames() {
		if name != "" {
			at[name] = i
		}
	}
	return at
}()

// builder makes one text.
type builder struct {
	out  strings.Builder
	kept []string
}

func (b *builder) keep(s string) {
	fmt.Fprintf(&b.out, `<x i="%d"></x>`, len(b.kept))
	b.kept = append(b.kept, s)
}

func (b *builder) text(s string) {
	b.out.WriteString(strings.ReplaceAll(escape(s), "\n", "<br>"))
}

// inline adds one text made of a line's words. Markdown is read only in a
// post's body, not in a title.
func (d *Doc) inline(s string, markdown bool) {
	if s == "" {
		return
	}

	b := &builder{}
	b.line(s, markdown)

	markup := b.out.String()
	if !hasLetters(markup) {
		// Nothing a translator could change: put back as it was.
		d.literal(s)
		return
	}

	d.parts = append(d.parts, part{text: len(d.Texts)})
	d.Texts = append(d.Texts, markup)
	d.kept = append(d.kept, b.kept)
}

func (b *builder) line(s string, markdown bool) {
	pos := 0
	for pos < len(s) {
		m := inlinePattern.FindStringSubmatchIndex(s[pos:])
		if m == nil {
			b.text(s[pos:])
			return
		}
		start, end := pos+m[0], pos+m[1]
		got := func(name string) (string, bool) {
			g := groups[name]
			if m[2*g] < 0 {
				return "", false
			}
			return s[pos+m[2*g] : pos+m[2*g+1]], true
		}

		b.text(s[pos:start])
		before := rune(0)
		if start > 0 {
			before = lastRune(s[:start])
		}

		switch {
		case matched(got, "code"), matched(got, "image"), matched(got, "autolink"), matched(got, "escape"):
			b.keep(s[start:end])

		case matched(got, "link"):
			label, _ := got("label")
			href, _ := got("href")
			if !markdown {
				b.keep(s[start:end])
				break
			}
			// A mention or a hashtag written as a link is kept whole.
			if strings.HasPrefix(label, "@") || strings.HasPrefix(label, "#") {
				b.keep(s[start:end])
				break
			}
			fmt.Fprintf(&b.out, `<a i="%d">`, len(b.kept))
			b.kept = append(b.kept, href)
			b.line(label, false)
			b.out.WriteString("</a>")

		case matched(got, "url"):
			url := s[start:end]
			trimmed := trimURL(url)
			b.keep(trimmed)
			end = start + len(trimmed)

		case matched(got, "mention"), matched(got, "hashtag"):
			// Only at the start of a word: an e-mail address, or "C#",
			// is words.
			if isWord(before) {
				b.text(s[start : start+1])
				end = start + 1
				break
			}
			b.keep(s[start:end])

		case matched(got, "bold"):
			if !markdown || isWord(before) {
				b.text(s[start : start+1])
				end = start + 1
				break
			}
			tag := "b"
			inner, ok := got("boldin")
			if !ok {
				inner, _ = got("boldin2")
				tag = "strong"
			}
			b.out.WriteString("<" + tag + ">")
			b.line(inner, false)
			b.out.WriteString("</" + tag + ">")

		case matched(got, "italic"):
			if !markdown || isWord(before) {
				b.text(s[start : start+1])
				end = start + 1
				break
			}
			tag := "i"
			inner, ok := got("italin")
			if !ok {
				inner, _ = got("italin2")
				tag = "em"
			}
			b.out.WriteString("<" + tag + ">")
			b.line(inner, false)
			b.out.WriteString("</" + tag + ">")
		}

		pos = end
	}
}

func matched(got func(string) (string, bool), name string) bool {
	_, ok := got(name)
	return ok
}

// trimURL leaves out what ends a sentence after an address, and a closing
// bracket that has no opening one in it.
func trimURL(url string) string {
	for len(url) > 0 {
		last := url[len(url)-1]
		switch {
		case strings.IndexByte(".,;:!?'\"", last) >= 0:
			url = url[:len(url)-1]
		case last == ')' && strings.Count(url, "(") < strings.Count(url, ")"):
			url = url[:len(url)-1]
		default:
			return url
		}
	}
	return url
}

// Rebuild puts the translations of Texts back in their places. A text left
// out of translated is put back as it was given.
func (d *Doc) Rebuild(translated []string) string {
	var out strings.Builder
	for _, p := range d.parts {
		if p.text < 0 {
			out.WriteString(p.literal)
			continue
		}
		markup := d.Texts[p.text]
		if p.text < len(translated) {
			markup = translated[p.text]
		}
		out.WriteString(unmark(markup, d.kept[p.text]))
	}
	return out.String()
}

// A tag in an answer.
var tagPattern = regexp.MustCompile(`<(/?)([a-zA-Z]+)((?:\s+[a-zA-Z-]+\s*=\s*"[^"]*")*)\s*(/?)>`)
var indexAttr = regexp.MustCompile(`(?i)\bi\s*=\s*"(\d+)"`)

// unmark is markup made Markdown again, with what was kept aside put back.
// Something kept that the translator lost is put at the end, so that no
// address or mention goes missing.
func unmark(markup string, kept []string) string {
	var out strings.Builder
	used := make([]bool, len(kept))
	var links []int // the address of each link still open

	pos := 0
	inside := false // within a placeholder, whose words are thrown away
	for _, m := range tagPattern.FindAllStringSubmatchIndex(markup, -1) {
		if !inside {
			out.WriteString(html.UnescapeString(markup[pos:m[0]]))
		}
		pos = m[1]

		closing := m[2] != m[3]
		selfClosing := m[8] != m[9]
		name := strings.ToLower(markup[m[4]:m[5]])
		if name == "x" && closing {
			inside = false
			continue
		}
		if inside {
			continue
		}
		attrs := markup[m[6]:m[7]]
		index := -1
		if a := indexAttr.FindStringSubmatch(attrs); a != nil {
			if n, err := strconv.Atoi(a[1]); err == nil && n < len(kept) {
				index = n
			}
		}

		switch {
		case name == "x" && !closing:
			if index >= 0 && !used[index] {
				out.WriteString(kept[index])
				used[index] = true
			}
			inside = !selfClosing
		case name == "a" && !closing:
			out.WriteString("[")
			links = append(links, index)
		case name == "a" && closing && len(links) > 0:
			index := links[len(links)-1]
			links = links[:len(links)-1]
			out.WriteString("]")
			if index >= 0 {
				fmt.Fprintf(&out, "(%s)", kept[index])
				used[index] = true
			}
		case name == "b":
			out.WriteString("**")
		case name == "strong":
			out.WriteString("__")
		case name == "i":
			out.WriteString("*")
		case name == "em":
			out.WriteString("_")
		case name == "br":
			out.WriteString("\n")
		}
	}
	if !inside {
		out.WriteString(html.UnescapeString(markup[pos:]))
	}

	for len(links) > 0 {
		index := links[len(links)-1]
		links = links[:len(links)-1]
		out.WriteString("]")
		if index >= 0 {
			fmt.Fprintf(&out, "(%s)", kept[index])
			used[index] = true
		}
	}

	for i, k := range kept {
		if !used[i] {
			out.WriteString(" " + k)
		}
	}
	return out.String()
}

// escape is text made safe inside markup.
func escape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// hasLetters is whether markup has any word in it outside its tags.
func hasLetters(markup string) bool {
	plain := html.UnescapeString(tagPattern.ReplaceAllString(markup, ""))
	for _, r := range plain {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func splitSpace(s string) (lead, words, trail string) {
	words = strings.TrimLeftFunc(s, unicode.IsSpace)
	lead = s[:len(s)-len(words)]
	trimmed := strings.TrimRightFunc(words, unicode.IsSpace)
	trail = words[len(trimmed):]
	return lead, trimmed, trail
}

func lastRune(s string) rune {
	r := []rune(s)
	return r[len(r)-1]
}

func isWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}
