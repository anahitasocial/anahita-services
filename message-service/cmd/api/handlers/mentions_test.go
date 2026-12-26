package handlers

import (
	"reflect"
	"testing"

	an_entities "anahita-libs/data/entities"
)

func person(id int64, alias string) *an_entities.AnahitaNode {
	return &an_entities.AnahitaNode{ID: id, Alias: alias}
}

// WHAT THIS GUARDS: a message tells only the people in its chat that it
// mentions them, by the name they go by here, whatever the case; never its
// writer, nobody on another server who shares a name, and each once.
func TestMentionedAreThoseInTheChat(t *testing.T) {
	people := []*an_entities.AnahitaNode{person(1, "worf"), person(2, "Dax"), person(3, "kira")}
	cases := []struct {
		text string
		want []int64
	}{
		{"@worf and @dax, look", []int64{1, 2}},
		{"@DAX @dax", []int64{2}},
		{"@kira wrote this", []int64{}},
		{"@worf@social.example is somebody else", nil},
		{"@worf@anahita.local is ours", []int64{1}},
		{"write to worf@example.org", nil},
		{"@spock is not in it", []int64{}},
		{"nobody", nil},
	}
	for _, c := range cases {
		got := mentioned(c.text, "anahita.local", people, 3)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %v, want %v", c.text, got, c.want)
		}
	}
}
