package main

import (
	"fmt"
	"strings"
	"time"
)

// LocalDate is the calendar day of `now` in the participant's zone. Every
// date the bot shows or writes goes through here: the Bot API never reports
// the client's zone, so the zone comes from telegram_links.tz.
func LocalDate(now time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	return now.In(loc).Format("2006-01-02")
}

// ParseISODate turns a stored `YYYY-MM-DD` into midnight UTC of that day.
// Calendar arithmetic on these values stays in UTC on purpose: no zone rules
// apply to a date that is already a civil day.
func ParseISODate(s string) (time.Time, error) {
	day, err := time.ParseInLocation("2006-01-02", s, time.UTC)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: %w", s, err)
	}
	return day, nil
}

// ParseZone validates an IANA zone name and returns it. UTC is accepted
// literally; everything else must be in the embedded tzdata (import _
// "time/tzdata" in main.go), so a bare server works.
//
// Every segment must start with a capital letter or a digit: macOS zoneinfo
// resolves "europe/moscow" on its case-insensitive filesystem while Linux
// does not, and a zone that only loads on the developer's machine is a bug.
func ParseZone(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("empty timezone")
	}
	if name == "UTC" {
		return "UTC", nil
	}
	if name == "Local" {
		return "", fmt.Errorf("unknown timezone %q", name)
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == "" {
			return "", fmt.Errorf("unknown timezone %q", name)
		}
		first := segment[0]
		if (first < 'A' || first > 'Z') && (first < '0' || first > '9') {
			return "", fmt.Errorf("unknown timezone %q", name)
		}
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return "", fmt.Errorf("unknown timezone %q", name)
	}
	return loc.String(), nil
}

// ZoneOf resolves a stored zone name with a fallback. A broken stored value
// must never crash a handler or silently shift dates to UTC.
func ZoneOf(name, fallback string) *time.Location {
	for _, candidate := range []string{name, fallback} {
		if candidate == "" {
			continue
		}
		if loc, err := time.LoadLocation(candidate); err == nil {
			return loc
		}
	}
	return time.UTC
}

// ShiftDays moves an ISO date by n days and returns it in the same format.
func ShiftDays(date string, n int) (string, error) {
	day, err := ParseISODate(date)
	if err != nil {
		return "", err
	}
	return day.AddDate(0, 0, n).Format("2006-01-02"), nil
}
