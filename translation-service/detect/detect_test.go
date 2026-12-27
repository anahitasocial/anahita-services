package detect

import "testing"

// What a server with Bergamot translates from, near enough.
var among = []string{
	"ar", "bg", "ca", "cs", "da", "de", "el", "en", "es", "et", "fa", "fi", "fr", "he", "hr",
	"hu", "id", "is", "it", "ja", "ko", "lt", "lv", "nb", "nl", "pl", "pt", "ro", "ru", "sk",
	"sl", "sq", "sr", "sv", "tr", "uk", "vi", "zh", "la", "eo", "th",
}

func TestLanguage(t *testing.T) {
	d := &Detector{}
	for _, c := range []struct{ want, text string }{
		{"de", "Rechtsanwältin in Berlin. Ich schreibe über Datenschutz, Urheberrecht und Verfassungsfragen."},
		{"de", "Lehrerin, Mutter, Radfahrerin."},
		{"en", "Librarian at Tycho Station. Books, maps and coffee."},
		{"fr", "Bibliothécaire, amoureuse des cartes anciennes et du café."},
		{"es", "Periodista en Ciudad de México. Escribo sobre ciencia y salud."},
		{"pt", "Professora de história em Lisboa."},
		{"ja", "京都在住のエンジニア。写真と古い地図が好きです。"},
		{"ko", "서울에서 사진을 찍습니다."},
		{"zh", "我是一名记者，住在上海。"},
		{"pl", "Dziennikarka z Krakowa."},
		{"ru", "Журналист из Москвы."},
		{"ar", "صحفية من القاهرة."},
		{"th", "นักข่าวจากกรุงเทพ"},
		// What pieces sets aside is not told.
		{"de", `Ich lese gern Bücher über Geschichte und Musik <x i="0"></x> <x i="1"></x>`},
		// Too short to tell.
		{"", "Hi!"},
		{"", "Moin"},
		{"", "東京"},
		{"", "Vancouver, BC"},
		// Short English, which lingua-go takes for Latin among them all.
		{"en", "Epidemiologist at the university, working in One Health"},
		// Nothing but what pieces set aside.
		{"", `<x i="0"></x> <x i="1"></x>`},
	} {
		if got := d.Language([]string{c.text}, among); got != c.want {
			t.Errorf("%q: got %q, want %q", c.text, got, c.want)
		}
	}
}

func TestLanguageOnlyAmongThoseGiven(t *testing.T) {
	d := &Detector{}
	german := []string{"Rechtsanwältin in Berlin. Ich schreibe über Datenschutz und Urheberrecht."}
	if got := d.Language(german, []string{"en", "fr"}); got == "de" {
		t.Errorf("told German, which was not among those given")
	}
	if got := d.Language(german, []string{"en"}); got != "" {
		t.Errorf("one language is nothing to choose from: got %q", got)
	}
	if got := d.Language(german, []string{"de", "en"}); got != "de" {
		t.Errorf("made again for new languages: got %q, want de", got)
	}
}
