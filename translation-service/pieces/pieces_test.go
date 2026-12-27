package pieces

import (
	"reflect"
	"strings"
	"testing"
)

// unchanged is what a translator that changes nothing answers.
func unchanged(d *Doc) string { return d.Rebuild(d.Texts) }

func TestWhatIsSent(t *testing.T) {
	cases := []struct {
		name string
		body string
		sent []string
	}{
		{"a plain paragraph", "Bonjour tout le monde.", []string{"Bonjour tout le monde."}},
		{"two paragraphs", "Un.\n\nDeux.", []string{"Un.", "Deux."}},
		{"a line break", "Un\ndeux", []string{"Un<br>deux"}},
		{"bold and italic", "Un **grand** et *petit* _mot_", []string{
			"Un <b>grand</b> et <i>petit</i> <em>mot</em>"}},
		{"a link", "Lisez [la note](https://social.example/n/1) ici", []string{
			`Lisez <a i="0">la note</a> ici`}},
		{"an address", "Voir https://social.example/a?b=1. Merci", []string{
			`Voir <x i="0"></x>. Merci`}},
		{"a mention and a hashtag", "Merci @amos@social.example pour #Tycho", []string{
			`Merci <x i="0"></x> pour <x i="1"></x>`}},
		{"a mention as a link", "Merci [@amos](https://social.example/@amos) !", []string{
			`Merci <x i="0"></x> !`}},
		{"not a mention", "amos@social.example a écrit", []string{"amos@social.example a écrit"}},
		{"code", "Lancez `make apply` maintenant", []string{`Lancez <x i="0"></x> maintenant`}},
		{"a list", "- un\n- deux", []string{"un", "deux"}},
		{"a heading", "## Le titre", []string{"Le titre"}},
		{"markup in the words", "a < b & c", []string{"a &lt; b &amp; c"}},
		{"only a link", "https://social.example/x", nil},
		{"a code block", "```\nlet x = 1\n```\nFin", []string{"Fin"}},
		{"snake case", "un nom_de_fichier ici", []string{"un nom_de_fichier ici"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := Markdown(c.body)
			if !reflect.DeepEqual(d.Texts, c.sent) {
				t.Fatalf("sent %q, want %q", d.Texts, c.sent)
			}
			if got := unchanged(d); got != c.body {
				t.Fatalf("put back as %q, want %q", got, c.body)
			}
		})
	}
}

func TestTheAnswerIsPutBack(t *testing.T) {
	d := Markdown("# Bonjour\n\nLisez [la note](https://social.example/n/1), **merci** @amos !\n- un\n- deux")
	got := d.Rebuild([]string{
		"Hello",
		`Read <a i="0">the note</a>, <b>thanks</b> <x i="1"></x>!`,
		"one",
		"two",
	})
	want := "# Hello\n\nRead [the note](https://social.example/n/1), **thanks** @amos!\n- one\n- two"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWhatATranslatorLosesIsKept(t *testing.T) {
	d := Markdown("Voir https://social.example/a et #Tycho")
	got := d.Rebuild([]string{`See and`})
	if !strings.Contains(got, "https://social.example/a") || !strings.Contains(got, "#Tycho") {
		t.Fatalf("lost what was kept: %q", got)
	}
}

func TestBergamotsSpacing(t *testing.T) {
	d := Markdown("Merci @amos pour #Tycho !")
	got := d.Rebuild([]string{`Thank you <x i="0">0</x> for <x i="1">1</x>!`})
	if got != "Thank you @amos for #Tycho!" {
		t.Fatalf("got %q", got)
	}
}

func TestSelfClosingAndEntities(t *testing.T) {
	d := Markdown("Merci @amos")
	got := d.Rebuild([]string{`Thanks <x i="0"/> &amp; bye &#39;`})
	if got != "Thanks @amos & bye '" {
		t.Fatalf("got %q", got)
	}
}

func TestPlainIsNotMarkdown(t *testing.T) {
	d := Plain("Le *grand* [jour] de @amos")
	if want := []string{`Le *grand* [jour] de <x i="0"></x>`}; !reflect.DeepEqual(d.Texts, want) {
		t.Fatalf("sent %q, want %q", d.Texts, want)
	}
	if got := unchanged(d); got != "Le *grand* [jour] de @amos" {
		t.Fatalf("put back as %q", got)
	}
}

func TestEmpty(t *testing.T) {
	if d := Markdown(""); len(d.Texts) != 0 || d.Rebuild(nil) != "" {
		t.Fatal("an empty body sends nothing and comes back empty")
	}
}
