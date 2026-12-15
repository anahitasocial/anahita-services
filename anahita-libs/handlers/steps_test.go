package handlers

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/labstack/echo/v4"
)

// An answer says how long each of its steps took, in the order they ran,
// and the whole.
func TestStepsSayHowLongEachTook(t *testing.T) {
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/feeds/actor/7/", nil), rec)

	steps := TimeSteps("actor feed")
	steps.Step("actor")
	steps.Step("browse")
	steps.Done(c)
	_ = c.NoContent(http.StatusOK)

	got := rec.Header().Get("Server-Timing")
	want := regexp.MustCompile(`^actor;dur=\d+\.\d, browse;dur=\d+\.\d, total;dur=\d+\.\d$`)
	if !want.MatchString(got) {
		t.Errorf("Server-Timing %q", got)
	}
}
