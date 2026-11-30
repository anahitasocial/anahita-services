package images

import (
	"bytes"
	"image"
	"os"
	"testing"
)

// THE RULE THIS GUARDS (anahita-web, 2026-11-29): a photo's colour
// profile, Display P3 as an iPhone takes one, is carried to every size
// written of it, so that its colours are shown as the camera meant; the
// test pictures were given Apple's own Display P3 profile with sips.
func TestEverySizeKeepsThePhotosColourProfile(t *testing.T) {
	for _, name := range []string{"testdata/display-p3.jpg", "testdata/display-p3.png"} {
		original, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		profile := ProfileOf(original)
		// An ICC profile says so at byte 36.
		if len(profile) < 128 || string(profile[36:40]) != "acsp" {
			t.Fatalf("%s: the profile read is %d bytes", name, len(profile))
		}

		fit, err := FitImage(original, 80)
		check(t, name+" fitted", fit, err, profile)
		longest, err := FitLongest(original, 60)
		check(t, name+" longest", longest, err, profile)
		square, err := SquareImage(original, 40)
		check(t, name+" square", square, err, profile)
	}

	// A PNG kept as a JPEG keeps it too.
	png, _ := os.ReadFile("testdata/display-p3.png")
	photo, kind, err := AsPhoto(png, "image/png")
	if err != nil || kind != "image/jpeg" {
		t.Fatalf("as a photo: %s %v", kind, err)
	}
	check(t, "as a photo", photo, nil, ProfileOf(png))
}

func check(t *testing.T, name string, written []byte, err error, profile []byte) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if !bytes.Equal(ProfileOf(written), profile) {
		t.Errorf("%s: its profile is %d bytes, not %d", name, len(ProfileOf(written)), len(profile))
	}
	if _, _, err := image.Decode(bytes.NewReader(written)); err != nil {
		t.Errorf("%s: no longer read as a picture: %v", name, err)
	}
}

// A profile larger than one JPEG segment holds is cut into several and put
// together again in order; a picture with none gains none; one that has
// one keeps its own.
func TestAProfileIsWrittenAndReadWhole(t *testing.T) {
	plain, err := FitImage(mustRead(t, "testdata/display-p3.jpg"), 0)
	if err != nil {
		t.Fatal(err)
	}
	plain = stripped(t, plain)
	if ProfileOf(plain) != nil {
		t.Fatal("the plain picture has a profile")
	}

	large := bytes.Repeat([]byte("0123456789abcdef"), 9000) // 144,000 bytes, three segments
	withLarge := WithProfile(plain, large)
	if !bytes.Equal(ProfileOf(withLarge), large) {
		t.Errorf("read back %d bytes of %d", len(ProfileOf(withLarge)), len(large))
	}
	if _, _, err := image.Decode(bytes.NewReader(withLarge)); err != nil {
		t.Errorf("no longer a picture: %v", err)
	}
	if again := WithProfile(withLarge, []byte("another")); !bytes.Equal(ProfileOf(again), large) {
		t.Error("a profile it had was replaced")
	}
	if got := keepProfile(plain, plain); !bytes.Equal(got, plain) {
		t.Error("a picture with no profile was changed")
	}
	if WithProfile([]byte("not a picture"), large) == nil {
		t.Error("what is not a picture came back as nothing")
	}
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// stripped is a JPEG written again by Go alone, with no profile.
func stripped(t *testing.T, data []byte) []byte {
	t.Helper()
	img, contentType, err := decodeImage(data)
	if err != nil {
		t.Fatal(err)
	}
	out, err := encodeImage(img, contentType)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
