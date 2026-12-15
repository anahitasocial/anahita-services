package handlers

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

// SlowAnswer is how long an answer may take before its steps are logged.
// A profile's feed takes under 0.1 s most of the time on banu.io and up to
// 0.35 s one time in ten (banu.io's speed plan, item 9): the log names the
// step that made it slow.
const SlowAnswer = 200 * time.Millisecond

// Steps times the steps of one answer. Each Step ends the one before it;
// Done sends them in a Server-Timing header, which a browser's network panel
// and curl -i show, and logs them when the whole took SlowAnswer or longer.
type Steps struct {
	name  string
	start time.Time
	last  time.Time
	took  []step
}

type step struct {
	name string
	took time.Duration
}

// TimeSteps starts timing an answer, named for the log.
func TimeSteps(name string) *Steps {
	now := time.Now()
	return &Steps{name: name, start: now, last: now}
}

// Step ends a step, named by what it did (one word, as Server-Timing wants).
func (s *Steps) Step(name string) {
	now := time.Now()
	s.took = append(s.took, step{name: name, took: now.Sub(s.last)})
	s.last = now
}

// Took records a step that ran alongside others, timed by whoever ran it.
// Together, they end where Mark is called: their times add up to more than
// the time they took, which says they ran at once.
func (s *Steps) Took(name string, took time.Duration) {
	s.took = append(s.took, step{name: name, took: took})
}

// Mark starts the next step now, after steps recorded with Took.
func (s *Steps) Mark() {
	s.last = time.Now()
}

// Done sets the Server-Timing header, before the answer is written.
func (s *Steps) Done(c echo.Context) {
	total := time.Since(s.start)
	parts := make([]string, 0, len(s.took)+1)
	for _, st := range s.took {
		parts = append(parts, fmt.Sprintf("%s;dur=%.1f", st.name, ms(st.took)))
	}
	parts = append(parts, fmt.Sprintf("total;dur=%.1f", ms(total)))
	c.Response().Header().Set("Server-Timing", strings.Join(parts, ", "))

	if total >= SlowAnswer {
		log.Printf("slow %s: %s", s.name, strings.Join(parts, ", "))
	}
}

func ms(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}
