// Package detect tells which language a text is in, where that can be told
// for sure (roadmap row 255 of anahita-web, plans/profile-translation.md).
// A profile from another server says no language, nor do many posts from
// there; Bergamot and DeepL translate, they do not detect.
//
// lingua-go, in its low accuracy mode, among the languages this server
// translates from alone: about 50 MB held and a millisecond a text. Its high
// accuracy mode errs less but holds 900 MB for the same languages.
//
// Measured on 400 About texts from other servers, nearly all in English
// (plans/profile-translation.md): taken from 0.95 sure, with three words or
// more, and without Latin and Esperanto, about one in a hundred is told
// wrong, where at 0.75 with every language one in twenty-five was. Most
// errors were short English taken for Latin.
package detect

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/pemistahl/lingua-go"
)

// Sure is how sure lingua-go must be of a language, from 0 to 1, for it to
// be taken. Below it, the text says no language.
const Sure = 0.95

// fewestLetters and fewestWords are the least a text must have to be told
// at all: "Hi!", "Moin" and "Vancouver, BC" could be many. Words are counted
// in the Latin alphabet.
const (
	fewestLetters = 8
	fewestWords   = 3
)

// never are the languages not told, though a provider translates from them:
// lingua-go takes much short English for Latin and Esperanto, and few write
// about themselves in either. A post its author says is in one is still
// translated.
var never = map[lingua.Language]bool{lingua.Latin: true, lingua.Esperanto: true}

// fewestHan is the least a text written in Chinese characters alone must
// have: "東京" is Japanese as much as Chinese. Kana says Japanese, and
// lingua-go knows it.
const fewestHan = 6

// Detector tells a text's language among the languages given it, and is
// made again when they change, as a provider's do when its catalogue is
// read.
type Detector struct {
	mu       sync.Mutex
	among    string
	detector lingua.LanguageDetector
}

// tags are what pieces marks a text up with, taken out before it is told.
var tags = regexp.MustCompile(`<[^>]*>`)

// Language is the language of texts, a field taken apart by pieces, as a
// language tag without a region ("de", "ja"), among the languages given; ""
// where it cannot be told for sure.
func (d *Detector) Language(texts []string, among []string) string {
	text := strings.Join(texts, "\n")
	text = tags.ReplaceAllString(text, " ")

	letters, han, kana, latin := 0, 0, 0, 0
	for _, r := range text {
		if unicode.Is(unicode.Latin, r) {
			latin++
		}
		switch {
		case unicode.Is(unicode.Han, r):
			han++
			letters++
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			kana++
			letters++
		case unicode.IsLetter(r):
			letters++
		}
	}
	if han > 0 && kana == 0 && han == letters && han < fewestHan {
		return ""
	}
	if han == 0 && kana == 0 && letters < fewestLetters {
		return ""
	}
	// Words are counted in the Latin alphabet alone, where lingua-go errs
	// most: Thai, among others, puts no spaces between them.
	if latin*2 > letters && words(text) < fewestWords {
		return ""
	}

	detector := d.detectorFor(among)
	if detector == nil {
		return ""
	}
	values := detector.ComputeLanguageConfidenceValues(text)
	if len(values) == 0 || values[0].Value() < Sure {
		return ""
	}
	code := strings.ToLower(values[0].Language().IsoCode639_1().String())
	if !slices.Contains(among, code) {
		return ""
	}
	return code
}

// detectorFor is the detector for these languages: the one made last, or a
// new one. nil where lingua-go knows fewer than two of them.
func (d *Detector) detectorFor(among []string) lingua.LanguageDetector {
	key := strings.Join(among, ",")
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.detector != nil && d.among == key {
		return d.detector
	}

	var languages []lingua.Language
	for _, code := range among {
		language := lingua.GetLanguageFromIsoCode639_1(lingua.GetIsoCode639_1FromValue(code))
		if language != lingua.Unknown && !never[language] {
			languages = append(languages, language)
		}
	}
	d.among = key
	if len(languages) < 2 {
		d.detector = nil
		return nil
	}
	d.detector = lingua.NewLanguageDetectorBuilder().
		FromLanguages(languages...).
		WithLowAccuracyMode().
		WithPreloadedLanguageModels().
		Build()
	return d.detector
}

// words counts what is written in letters, between spaces and punctuation.
func words(text string) int {
	return len(strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’'
	}))
}
