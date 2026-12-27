package handlers

import (
	"errors"
	"slices"

	lib_entities "anahita-libs/data/entities"
	"anahita-libs/moderation"

	"auth/data/repositories"
)

// The moderation log as auth-service uses it: writing it, and reading a
// person's standing and an appeal's answer. Administrators browse it in
// moderation-service.
type fakeModerationLog struct {
	// An appeal's answer, and the decision's action.
	status, note, action string
	// The decisions about people, for the sign-in page.
	standings []*repositories.Standing
	// Standing fails.
	broken bool
}

func (f *fakeModerationLog) Log(moderation.Entry) {}

func (f *fakeModerationLog) Answer(appealID int64) (string, string, string, error) {
	return f.status, f.note, f.action, nil
}

// Standing is the latest of the given decisions about anybody: the tests
// have one person at a time.
func (f *fakeModerationLog) Standing(personID int64, actions ...string) (*repositories.Standing, error) {
	if f.broken {
		return nil, errors.New("the log is down")
	}
	var latest *repositories.Standing
	for _, s := range f.standings {
		if slices.Contains(actions, s.Action) && (latest == nil || s.LogID > latest.LogID) {
			latest = s
		}
	}
	return latest, nil
}

func (f *fakeModerationLog) Why(id int64) (lib_entities.Moderation, error) {
	return lib_entities.Moderation{Rule: "Be kind", Reason: "Insults in replies."}, nil
}
