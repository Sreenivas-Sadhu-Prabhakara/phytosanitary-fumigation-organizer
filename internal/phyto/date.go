package phyto

import (
	"fmt"
	"strings"
	"time"
)

// ISO is the only date format read or written: YYYY-MM-DD, which is what an
// <input type="date"> sends. Every date here is a calendar day printed on a
// paper — a sailing date, a treatment date — so it is kept as that string and
// only turned into a time for arithmetic, always at midnight UTC so no zone
// can shift it by a day.
const ISO = "2006-01-02"

// ParseDate reads YYYY-MM-DD. An empty string is "not recorded" and parses to
// the zero time without error; callers that need a date check IsZero.
func ParseDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(ISO, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date in the form YYYY-MM-DD", raw)
	}
	return t, nil
}

// mustDate is ParseDate for values already validated on the way in.
func mustDate(raw string) time.Time {
	t, _ := ParseDate(raw)
	return t
}

// FormatDate renders a day, or "" for the zero time.
func FormatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(ISO)
}

// AddDays moves a day by n calendar days.
func AddDays(t time.Time, n int) time.Time { return t.AddDate(0, 0, n) }

// DaysBetween is the whole number of calendar days from a to b (b − a).
func DaysBetween(a, b time.Time) int {
	return int(b.Sub(a).Hours() / 24)
}

// Today is the current local calendar day, as midnight UTC.
func Today() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}
