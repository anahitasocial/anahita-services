package federation

import (
	"time"
	// Every zone's rules, built into the program: the images the services
	// run in have no zone database of their own.
	_ "time/tzdata"
)

// EventTimes says when an event is, in its own zone, as other servers and
// Bluesky are told it (roadmap row 200): "Saturday 19 December 2026, 18:00
// to 21:00, Europe/London", or with both days when it runs past one. A zone
// that is not known is UTC.
func EventTimes(startsAt, endsAt time.Time, zone string) string {
	location, err := time.LoadLocation(zone)
	if err != nil || zone == "" {
		location, zone = time.UTC, "UTC"
	}
	start, end := startsAt.In(location), endsAt.In(location)
	const day, hour = "Monday 2 January 2006", "15:04"
	if start.Format("2006-01-02") == end.Format("2006-01-02") {
		return start.Format(day) + ", " + start.Format(hour) + " to " + end.Format(hour) + ", " + zone
	}
	return start.Format(day+", "+hour) + " to " + end.Format(day+", "+hour) + ", " + zone
}
