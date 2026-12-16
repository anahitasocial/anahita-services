package feeds

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestParseTidiesAndKeeps(t *testing.T) {
	def, err := Parse([]byte(`{
		"sources": {"following": true, "actors": [5, 5, 9]},
		"filters": {"media_types": ["photo", "note", "photo"], "hashtags_any": [" #Garden ", "seeds", "GARDEN"], "keywords_any": ["  heirloom   tomato "], "language": "FR"},
		"exclude": {"keywords": ["spam"]}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	if got := fmt.Sprint(def.Sources.Actors); got != "[5 9]" {
		t.Errorf("actors %s", got)
	}
	if got := fmt.Sprint(def.Filters.Hashtags); got != "[garden seeds]" {
		t.Errorf("hashtags %s", got)
	}
	if got := fmt.Sprint(def.Filters.Keywords); got != "[heirloom tomato]" {
		t.Errorf("keywords %s", got)
	}
	if got := fmt.Sprint(def.Filters.MediaTypes); got != "[photo note]" {
		t.Errorf("media types %s", got)
	}
	if def.Filters.Language != "fr" || def.Order != OrderNewest || def.IncludeReplies {
		t.Errorf("language %q, order %q, replies %v", def.Filters.Language, def.Order, def.IncludeReplies)
	}

	// What is stored reads back the same.
	again, err := Parse(def.JSON())
	if err != nil {
		t.Fatal(err)
	}
	if string(again.JSON()) != string(def.JSON()) {
		t.Errorf("stored form changed on a second reading:\n%s\n%s", def.JSON(), again.JSON())
	}
	if !strings.Contains(string(def.JSON()), `"locations_any":[]`) {
		t.Errorf("an empty list was left out: %s", def.JSON())
	}
}

func TestParseRefuses(t *testing.T) {
	many := func(n int, item func(i int) string) string {
		items := make([]string, n)
		for i := range items {
			items[i] = item(i)
		}
		return "[" + strings.Join(items, ",") + "]"
	}
	number := func(i int) string { return fmt.Sprint(i + 1) }
	word := func(i int) string { return fmt.Sprintf(`"word%d"`, i) }

	cases := map[string]struct {
		raw  string
		want Refusal
	}{
		"nothing":                   {``, RefusedMalformed},
		"not json":                  {`{`, RefusedMalformed},
		"two values":                {`{"sources":{"following":true}} {}`, RefusedMalformed},
		"a key not known":           {`{"sources":{"following":true},"sql":"1=1"}`, RefusedUnknownField},
		"a nested key":              {`{"sources":{"following":true,"everyone":true}}`, RefusedUnknownField},
		"the whole site":            {`{}`, RefusedTooBroad},
		"every photo":               {`{"filters":{"media_types":["photo"]}}`, RefusedTooBroad},
		"every group's post":        {`{"filters":{"actor_types":["group"]}}`, RefusedTooBroad},
		"everything from elsewhere": {`{"filters":{"origin":"elsewhere"}}`, RefusedTooBroad},
		"a kind of post":            {`{"sources":{"following":true},"filters":{"media_types":["podcast"]}}`, RefusedMediaType},
		"a kind of profile":         {`{"sources":{"following":true},"filters":{"actor_types":["planet"]}}`, RefusedActorType},
		"an order":                  {`{"sources":{"following":true},"order":"top"}`, RefusedOrder},
		"fewer than no reactions":   {`{"sources":{"following":true},"filters":{"min_reactions":-1}}`, RefusedMinReactions},
		"too many reactions":        {`{"sources":{"following":true},"filters":{"min_reactions":1001}}`, RefusedMinReactions},
		"a way of matching":         {`{"sources":{"following":true},"match":"some"}`, RefusedMatch},
		"a language":                {`{"sources":{"following":true},"filters":{"language":"en'; --"}}`, RefusedLanguage},
		"a short keyword":           {`{"filters":{"keywords_any":["a"]}}`, RefusedKeywordLength},
		"a hashtag":                 {`{"filters":{"hashtags_any":["two words"]}}`, RefusedHashtag},
		"an actor":                  {`{"sources":{"actors":[0]}}`, RefusedActor},
		"a place":                   {`{"filters":{"locations_any":[-1]}}`, RefusedLocation},
		"an author":                 {`{"filters":{"authors":[0]}}`, RefusedActor},
		"too many authors":          {`{"filters":{"authors":` + many(MaxActors+1, number) + `}}`, RefusedTooManyActors},
		"too many actors":           {`{"sources":{"actors":` + many(MaxActors+1, number) + `}}`, RefusedTooManyActors},
		"too many hashtags":         {`{"filters":{"hashtags_any":` + many(MaxHashtags+1, word) + `}}`, RefusedTooManyTags},
		"too many keywords":         {`{"filters":{"keywords_any":` + many(MaxKeywords+1, word) + `}}`, RefusedTooManyWords},
		"too many places":           {`{"filters":{"locations_any":` + many(MaxLocations+1, number) + `}}`, RefusedTooManyPlaces},
		"too many left out":         {`{"sources":{"following":true},"exclude":{"hashtags":` + many(MaxHashtags+1, word) + `}}`, RefusedTooManyTags},
	}

	for name, c := range cases {
		_, err := Parse([]byte(c.raw))
		got, ok := AsRefusal(err)
		if !ok || got != c.want {
			t.Errorf("%s: got %v, want %s", name, err, c.want)
		}
	}
}

// The whole site may be looked at through a hashtag, a keyword or a place.
func TestParseAllowsTheSiteThroughANarrowing(t *testing.T) {
	for _, raw := range []string{
		`{"filters":{"hashtags_any":["garden"]}}`,
		`{"filters":{"keywords_any":["compost"]}}`,
		`{"filters":{"locations_any":[42]}}`,
		`{"filters":{"actor_types":["group"],"hashtags_any":["garden"]}}`,
	} {
		if _, err := Parse([]byte(raw)); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
}

func TestEntityTypes(t *testing.T) {
	def := &Definition{Sources: Sources{Following: true}}
	if err := def.Check(); err != nil {
		t.Fatal(err)
	}
	if got := len(def.MediaEntityTypes()); got != 8 {
		t.Errorf("no kind chosen is every kind, got %d", got)
	}
	if got := len(def.ActorEntityTypes()); got != 0 {
		t.Errorf("no kind of profile chosen is any, got %d", got)
	}

	def.Filters.MediaTypes = []string{"photo"}
	def.Filters.ActorTypes = []string{"event", "group"}
	if got := fmt.Sprint(def.MediaEntityTypes()); got != "[node.medium.photo-service.photo.v1]" {
		t.Errorf("media %s", got)
	}
	// Groups, like people, are groups here and on other servers alike.
	if got := fmt.Sprint(def.ActorEntityTypes()); got != "[node.actor.actor-service.event.v1 node.actor.group-service.group.v1 node.actor.activitypub-service.group.v1]" {
		t.Errorf("actors %s", got)
	}

	// People are people here and on other servers alike.
	def.Filters.ActorTypes = []string{"person"}
	if got := fmt.Sprint(def.ActorEntityTypes()); got != "[node.actor.person-service.person.v1 node.actor.activitypub-service.person.v1 node.actor.atproto-service.person.v1]" {
		t.Errorf("people %s", got)
	}
}

func TestCursorGoesThereAndBack(t *testing.T) {
	if got := (Cursor{}).String(); got != "" {
		t.Errorf("the start of a feed is %q", got)
	}

	start, err := ParseCursor("")
	if err != nil || !start.IsZero() {
		t.Errorf("empty: %v %v", start, err)
	}

	sent := Cursor{CreatedAt: time.Unix(1790000000, 0).UTC(), ID: 4217}
	back, err := ParseCursor(sent.String())
	if err != nil || !back.CreatedAt.Equal(sent.CreatedAt) || back.ID != sent.ID {
		t.Errorf("got %v %v, want %v", back, err, sent)
	}

	for _, bad := range []string{"!!", "bm90IGEgY3Vyc29y", "MTIz", "MC4w"} {
		if _, err := ParseCursor(bad); err == nil {
			t.Errorf("%q was read as a cursor", bad)
		}
	}
}

func TestStoredGoesThereAndBack(t *testing.T) {
	def, err := Parse([]byte(`{"filters":{"hashtags_any":["garden"]}}`))
	if err != nil {
		t.Fatal(err)
	}

	back, err := ReadStored(NewStored(def, "hashtag").JSON())
	if err != nil || back.Icon != "hashtag" || string(back.Definition.JSON()) != string(def.JSON()) {
		t.Fatalf("read back %+v (%v)", back, err)
	}

	// A picture that is not one of ours is the default.
	if got := NewStored(def, "skull").Icon; got != DefaultIcon {
		t.Errorf("an unknown picture was kept as %q", got)
	}
	unknown, err := ReadStored([]byte(`{"definition":{"sources":{"following":true}},"icon":"skull"}`))
	if err != nil || unknown.Icon != DefaultIcon {
		t.Errorf("an unknown picture was read as %+v (%v)", unknown, err)
	}

	// A definition alone, as the first feeds were kept.
	old, err := ReadStored(def.JSON())
	if err != nil || old.Icon != DefaultIcon || len(old.Definition.Filters.Hashtags) != 1 {
		t.Errorf("a definition alone was read as %+v (%v)", old, err)
	}

	// What is wrong with a definition is still what is said.
	for raw, want := range map[string]Refusal{
		`{"definition":{},"icon":"feed"}`:          RefusedTooBroad,
		`{"definition":{"sql":"1"},"icon":"feed"}`: RefusedUnknownField,
		`not json`: RefusedMalformed,
		`{"sources":{"following":true},"extra":true}`: RefusedUnknownField,
	} {
		_, err := ReadStored([]byte(raw))
		if got, ok := AsRefusal(err); !ok || got != want {
			t.Errorf("%s: got %v, want %s", raw, err, want)
		}
	}

	if !ValidIcon("feed") || ValidIcon("") || ValidIcon("skull") {
		t.Error("which pictures there are is wrong")
	}
}

// An area is a point and a radius within reason, and enough on its own to
// look at the whole site; where a post was written is one of three.
func TestNearAndOrigin(t *testing.T) {
	// The site's own timeline: everything written here, with nothing else
	// to match (roadmap row 175).
	if _, err := Parse([]byte(`{"filters":{"origin":"here"}}`)); err != nil {
		t.Errorf("a feed of what was written here is refused: %v", err)
	}
	near, err := Parse([]byte(`{"filters":{"near":{"latitude":49.28,"longitude":-123.12,"radius_km":10}}}`))
	if err != nil {
		t.Fatalf("near me, alone: %v", err)
	}
	if !near.Narrows() || near.Filters.Near.RadiusKm != 10 {
		t.Errorf("%+v", near.Filters.Near)
	}

	for _, bad := range []string{
		`{"filters":{"near":{"latitude":91,"longitude":0,"radius_km":10}}}`,
		`{"filters":{"near":{"latitude":0,"longitude":-181,"radius_km":10}}}`,
		`{"filters":{"near":{"latitude":0,"longitude":0,"radius_km":0}}}`,
		`{"filters":{"near":{"latitude":0,"longitude":0,"radius_km":501}}}`,
	} {
		if _, err := Parse([]byte(bad)); err != RefusedNear {
			t.Errorf("%s: %v, want invalid_near", bad, err)
		}
	}

	from, err := Parse([]byte(`{"filters":{"hashtags_any":["dweb"],"origin":"Elsewhere"}}`))
	if err != nil || from.Filters.Origin != OriginElsewhere {
		t.Errorf("origin: %v %+v", err, from)
	}
	if _, err := Parse([]byte(`{"filters":{"hashtags_any":["dweb"],"origin":"mars"}}`)); err != RefusedOrigin {
		t.Errorf("origin mars: %v", err)
	}
}

// A live area keeps its radius and no point, and is read around wherever its
// reader is.
func TestALiveAreaIsWhereverItsReaderIs(t *testing.T) {
	def, err := Parse([]byte(`{"filters":{"near":{"live":true,"latitude":49.28,"longitude":-123.12,"radius_km":10}}}`))
	if err != nil {
		t.Fatalf("live: %v", err)
	}
	def.ForgetPoint()
	if !def.NeedsPoint() || def.Filters.Near.Latitude != 0 {
		t.Errorf("kept a point: %+v", def.Filters.Near)
	}
	if !def.AtPoint(49.28271, -123.12074) || def.NeedsPoint() || def.Filters.Near.Latitude != 49.283 {
		t.Errorf("read around: %+v", def.Filters.Near)
	}
	if def.AtPoint(95, 0) {
		t.Error("a point that is not one")
	}

	fixed, _ := Parse([]byte(`{"filters":{"near":{"latitude":49.28,"longitude":-123.12,"radius_km":10}}}`))
	fixed.ForgetPoint()
	if fixed.NeedsPoint() || !fixed.AtPoint(1, 1) || fixed.Filters.Near.Latitude != 49.28 {
		t.Errorf("a fixed area keeps its own point: %+v", fixed.Filters.Near)
	}
}

// Any or all (roadmap row 149): a definition that says nothing is all, as
// every feed saved before was; any is kept; and a feed of any still needs
// something to match.
func TestMatchIsAllUnlessItSaysAny(t *testing.T) {
	old, err := Parse([]byte(`{"sources":{"actors":[7]},"filters":{"hashtags_any":["ceres"]}}`))
	if err != nil || old.Match != "" || old.MatchesAny() {
		t.Errorf("a definition from before: %v, match %q", err, old.Match)
	}
	anyOf, err := Parse([]byte(`{"sources":{"actors":[7]},"filters":{"hashtags_any":["ceres"]},"match":"ANY"}`))
	if err != nil || anyOf.Match != MatchAny || !anyOf.MatchesAny() {
		t.Errorf("any: %v, match %q", err, anyOf.Match)
	}
	all, err := Parse([]byte(`{"sources":{"actors":[7]},"match":"all"}`))
	if err != nil || all.Match != "" {
		t.Errorf("all is kept as nothing: %v, match %q", err, all.Match)
	}
	if _, err := Parse([]byte(`{"filters":{"media_types":["photo"]},"match":"any"}`)); err != RefusedTooBroad {
		t.Errorf("any with nothing to match: %v", err)
	}
}

// Explore's Posts tab as a definition (anahita-web roadmap row 185): what
// was written here, by people who chose to be discovered, that others
// answered, leaving out what the reader follows. It keeps its keys when
// stored and read again.
func TestParseExploreKeys(t *testing.T) {
	def, err := Parse([]byte(`{
		"filters": {"origin": "here", "min_reactions": 2, "discoverable_only": true},
		"exclude": {"following": true}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if def.Filters.MinReactions != 2 || !def.Filters.DiscoverableOnly || !def.Exclude.Following {
		t.Fatalf("keys not read: %+v", def)
	}

	again, err := Parse(def.JSON())
	if err != nil {
		t.Fatal(err)
	}
	if string(again.JSON()) != string(def.JSON()) {
		t.Errorf("stored form changed on a second reading:\n%s\n%s", def.JSON(), again.JSON())
	}

	// Left out of what is stored when not asked for, so that a feed saved
	// before reads the same.
	plain, _ := Parse([]byte(`{"sources":{"following":true}}`))
	stored := string(plain.JSON())
	if strings.Contains(stored, "min_reactions") || strings.Contains(stored, "discoverable_only") ||
		strings.Count(stored, `"following"`) != 1 {
		t.Errorf("a key stored though not asked for: %s", stored)
	}
}

// Explore's own definition passes its own rules, whatever the setting.
func TestExploreIsAFeedLikeAnyOther(t *testing.T) {
	for _, n := range []int{-3, 0, 1, 5000} {
		def := Explore(n)
		again, err := Parse(def.JSON())
		if err != nil {
			t.Fatalf("Explore(%d): %v", n, err)
		}
		if again.Filters.MinReactions < 0 || again.Filters.MinReactions > MaxMinReactions ||
			!again.Filters.DiscoverableOnly || !again.Exclude.Following || again.Filters.Origin != "" {
			t.Errorf("Explore(%d) read back as %s", n, again.JSON())
		}
	}
	// Everything from everywhere is still too broad, but for those who
	// chose to be discovered.
	if _, err := Parse([]byte(`{"filters":{"min_reactions":1}}`)); err != RefusedTooBroad {
		t.Errorf("everything answered %v", err)
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-16): who wrote a post narrows a
// feed, and is enough to look at the whole site through: "every coffee I
// had" is a hashtag and its author. Left out of what is stored when not
// asked for, so that a feed saved before reads the same.
func TestAuthorsNarrow(t *testing.T) {
	def, err := Parse([]byte(`{"filters":{"authors":[7,7,9]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(def.Filters.Authors) != 2 || !def.Narrows() {
		t.Errorf("authors %v, narrows %v", def.Filters.Authors, def.Narrows())
	}
	again, err := Parse(def.JSON())
	if err != nil || len(again.Filters.Authors) != 2 {
		t.Fatalf("stored and read again: %v %+v", err, again)
	}
	plain, _ := Parse([]byte(`{"sources":{"following":true}}`))
	if strings.Contains(string(plain.JSON()), "authors") {
		t.Errorf("authors stored though not asked for: %s", plain.JSON())
	}
}
