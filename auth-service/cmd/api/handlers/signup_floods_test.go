package handlers

import (
	"testing"
	"time"

	"auth/config"
	"auth/data/entities"
	"auth/data/repositories"
)

// fakeFloods is today's count, the last time an administrator was about,
// and whose turn it is to tell them.
type fakeFloods struct {
	made      int
	lastAbout time.Time
	claimed   []string
}

func (f *fakeFloods) AccountsToday() (int, error) { return f.made, nil }
func (f *fakeFloods) AddAccount() error {
	f.made++
	return nil
}

// Not this copy's turn: nothing is sent from a test.
func (f *fakeFloods) Claim(kind string, _ time.Time) (bool, error) {
	f.claimed = append(f.claimed, kind)
	return false, nil
}
func (f *fakeFloods) AdministratorsLastAbout() (time.Time, error) { return f.lastAbout, nil }

func floodEnv(most int, floods *fakeFloods) *Env {
	lastAbout.Lock()
	lastAbout.read = time.Time{}
	lastAbout.Unlock()
	return &Env{
		Config: &config.Config{SignupDailyMax: most},
		Repos:  &repositories.Repositories{SignupFloods: floods},
	}
}

func TestFloodGate(t *testing.T) {
	about := time.Now().Add(-time.Hour)
	away := time.Now().Add(-8 * 24 * time.Hour)
	for _, c := range []struct {
		name      string
		most      int
		made      int
		lastAbout time.Time
		want      string
	}{
		{"open, under the cap", 200, 199, about, ""},
		{"the cap is reached", 200, 200, about, entities.SignupQueuedCap},
		{"no cap", 0, 5000, about, ""},
		{"nobody about for a week", 200, 0, away, entities.SignupQueuedAway},
		{"nobody about ever", 200, 0, time.Time{}, entities.SignupQueuedAway},
		{"the cap before the absence", 200, 200, away, entities.SignupQueuedCap},
	} {
		floods := &fakeFloods{made: c.made, lastAbout: c.lastAbout}
		if got := floodEnv(c.most, floods).floodGate(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The administrators are told of the cap once a day: asked for the
// notice, not sent it each time.
func TestCapIsToldThroughAClaim(t *testing.T) {
	floods := &fakeFloods{made: 3, lastAbout: time.Now()}
	floodEnv(3, floods).floodGate()
	if len(floods.claimed) != 1 || floods.claimed[0] != repositories.SignupNoticeCap {
		t.Errorf("%v", floods.claimed)
	}
}

func TestSignupDailyMaxSetting(t *testing.T) {
	for most, want := range map[int]int{200: 200, 0: 0, -3: 0} {
		if got := (&config.Config{SignupDailyMax: most}).GetSignupDailyMax(); got != want {
			t.Errorf("%d: %d", most, got)
		}
	}
	for reason, want := range map[string]bool{"": false, "optional": false, "required": true, " Required ": true} {
		if got := (&config.Config{SignupReason: reason}).SignupReasonRequired(); got != want {
			t.Errorf("%q: %v", reason, got)
		}
	}
}
