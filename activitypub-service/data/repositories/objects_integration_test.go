package repositories

import "testing"

// THE RULE THIS GUARDS: each object is kept as its kind, so that a
// collection is deleted, added to and taken from as a collection, not
// as a note.
func TestEachObjectIsKeptAsItsKind(t *testing.T) {
	db := missedDB(t)
	objects := NewObjects(db)

	for i, kind := range []string{KindNote, KindRepost, KindCollection, ""} {
		object := &Object{NodeID: int64(700 + i), UUID: "00000000-0000-0000-0000-00000000070" + string(rune('0'+i)), ActorID: 3, Kind: kind}
		if begun, err := objects.Begin(object); err != nil || !begun {
			t.Fatalf("%q begun %v: %v", kind, begun, err)
		}
		want := kind
		if want == "" {
			want = KindNote
		}
		if read, err := objects.Read(object.NodeID); err != nil || read == nil || read.Kind != want {
			t.Errorf("%q read %+v: %v", kind, read, err)
		}
	}
}
