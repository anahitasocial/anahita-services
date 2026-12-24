package moderation

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"

	"anahita-libs/data/entities"
)

// Every action has a kind, so that each is found by a filter: read from
// the constants themselves, so that one added without a kind fails here.
func TestEveryActionHasAKind(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "actions.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	actions := 0
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || len(spec.Values) != 1 || strings.HasPrefix(spec.Names[0].Name, "Kind") {
			return true
		}
		literal, ok := spec.Values[0].(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true
		}
		action, _ := strconv.Unquote(literal.Value)
		actions++
		if KindOf(action) == "" {
			t.Errorf("%s (%s) has no kind", spec.Names[0].Name, action)
		}
		return true
	})
	if actions != len(kindOf) {
		t.Errorf("%d actions, %d with a kind", actions, len(kindOf))
	}
	all := 0
	for _, kind := range Kinds {
		all += len(ActionsOf(kind))
	}
	if all != len(kindOf) {
		t.Errorf("the kinds hold %d actions of %d", all, len(kindOf))
	}
}

// A profile is named by its handle, a post by its title or else its
// opening words, on one line, cut to what is kept.
func TestWhatSomethingIsCalled(t *testing.T) {
	person := &entities.AnahitaNode{Type: "node.actor.person-service.person.v1", Alias: "amos", Name: "Amos Burton"}
	if got := NameOf(person); got != "amos" {
		t.Errorf("a person: %q", got)
	}
	titled := &entities.AnahitaNode{Type: "node.medium.article-service.article.v1", Name: " On Ceres ", Body: "Long words"}
	if got := NameOf(titled); got != "On Ceres" {
		t.Errorf("an article: %q", got)
	}
	note := &entities.AnahitaNode{Type: "node.medium.text-service.note.v1", Body: "Water\n\nfrom   the rings"}
	if got := NameOf(note); got != "Water from the rings" {
		t.Errorf("a note: %q", got)
	}
	if NameOf(nil) != "" {
		t.Error("nothing is called something")
	}
	long := cut(strings.Repeat("é", 200))
	if n := len([]rune(long)); n != nameMax || !strings.HasSuffix(long, "…") {
		t.Errorf("cut to %d: %q", n, long)
	}
}
