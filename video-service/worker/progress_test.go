package worker

import (
	"context"
	"testing"
	"time"

	"video/encode"
)

// THE RULE THIS GUARDS (the user, 2026-12-19, anahita-web row 226): how
// much of an upload is made is kept as it goes, so that it is seen to
// move: never back, at most every few seconds, the whole of it at once,
// and a step's seconds told as its share of the whole.
func TestProgressIsKeptAsItGoes(t *testing.T) {
	uploads := &fakeUploads{}
	clock := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	track := &tracker{uploads: uploads, id: "u", now: func() time.Time { return clock }}

	track.at(5)
	track.at(10) // too soon after
	clock = clock.Add(4 * time.Second)
	track.at(3) // never back
	track.at(20)
	track.at(100) // the whole, at once
	if got := uploads.progress; len(got) != 3 || got[0] != 5 || got[1] != 20 || got[2] != 100 {
		t.Fatalf("kept %v", got)
	}
}

func TestAStepsSecondsAreItsShare(t *testing.T) {
	uploads := &fakeUploads{}
	clock := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	track := &tracker{uploads: uploads, id: "u", now: func() time.Time { clock = clock.Add(time.Minute); return clock }}

	ctx := track.step(context.Background(), 5, 55, 100)
	report := encode.ProgressOf(ctx)
	report(50)  // half the sound: 30
	report(400) // past its end: 55
	if got := uploads.progress; len(got) != 3 || got[0] != 5 || got[1] != 30 || got[2] != 55 {
		t.Fatalf("kept %v", got)
	}

	var none *tracker
	none.at(50) // no tracker: nothing, no panic
	if none.step(context.Background(), 0, 1, 1) == nil {
		t.Fatal("no context")
	}
}
