package constants

import "testing"

// Twenty unless the installation says a number of days, a whole one above
// nought.
func TestAppealDays(t *testing.T) {
	for value, want := range map[string]int{"": 20, "7": 7, " 30 ": 30, "0": 20, "-3": 20, "soon": 20} {
		t.Setenv(EnvAppealDays, value)
		if got := AppealDays(); got != want {
			t.Errorf("%q: got %d, want %d", value, got, want)
		}
	}
}
