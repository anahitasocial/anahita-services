package videos

import "testing"

// An album's recordings are asked for by number, from 1 (anahita-web row
// 205); anything else is not one of them.
func TestRecordingFile(t *testing.T) {
	if RecordingFile(3) != "audio-3.m4a" {
		t.Fatalf("got %q", RecordingFile(3))
	}
	for name, want := range map[string]int{"audio-1.m4a": 1, "audio-20.m4a": 20} {
		if n, ok := RecordingNumber(name); !ok || n != want {
			t.Errorf("%s: %d %v", name, n, ok)
		}
	}
	for _, name := range []string{"audio.m4a", "audio-0.m4a", "audio-03.m4a", "audio-2.m4a.jpg", "audio-x.m4a"} {
		if _, ok := RecordingNumber(name); ok {
			t.Errorf("%s read as a recording", name)
		}
	}
}

// Every file of an album is removed with its post, the first once.
func TestAudioKeysOfAlbum(t *testing.T) {
	audio := &Audio{Key: "a/1.m4a", Cover: "a/cover.jpg", Album: []Recording{{Key: "a/1.m4a"}, {Key: "b/2.m4a"}}}
	keys := audio.Keys()
	if len(keys) != 3 || keys[2] != "b/2.m4a" {
		t.Fatalf("keys %v", keys)
	}
}

func TestAlbumMax(t *testing.T) {
	t.Setenv(EnvAudioMaxFiles, "")
	if AlbumMax() != 20 {
		t.Fatal("not 20 by default")
	}
	t.Setenv(EnvAudioMaxFiles, "8")
	if AlbumMax() != 8 {
		t.Fatal("not as set")
	}
	t.Setenv(EnvAudioMaxFiles, "50")
	if AlbumMax() != 20 {
		t.Fatal("past the ceiling")
	}
}

// An album's recordings are renamed, one name each, in order; nothing
// else of them changes, and a name left empty, or names that do not fit,
// change nothing.
func TestRenameAlbum(t *testing.T) {
	meta, _ := AudioIntoMeta(nil, &Audio{Key: "a", Name: "One", Album: []Recording{{Name: "One", Key: "a"}, {Name: "Two", Key: "b"}}})
	renamed, ok := RenameAlbum(meta, []string{" Dawn ", "Dusk"})
	audio := AudioFromMeta(renamed)
	if !ok || audio.Name != "Dawn" || audio.Album[1].Name != "Dusk" || audio.Album[1].Key != "b" {
		t.Fatalf("%v %+v", ok, audio)
	}
	for _, names := range [][]string{{"Dawn"}, {"Dawn", " "}, {"a", "b", "c"}} {
		if _, ok := RenameAlbum(meta, names); ok {
			t.Errorf("%q taken", names)
		}
	}
	alone, _ := AudioIntoMeta(nil, &Audio{Key: "a"})
	if _, ok := RenameAlbum(alone, []string{"x"}); ok {
		t.Error("a sound alone renamed as an album")
	}
}
