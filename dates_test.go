package main

import (
	"testing"
	"time"
)

func TestLocalDateFollowsTheZone(t *testing.T) {
	msk, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	// 20:00 UTC is 23:00 in Moscow and 01:30 the next day in Kolkata.
	at := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	if got := LocalDate(at, msk); got != "2026-12-16" {
		t.Errorf("Moscow date = %q", got)
	}
	if got := LocalDate(at, kolkata); got != "2026-12-17" {
		t.Errorf("Kolkata date = %q, want the next civil day", got)
	}
}

func TestParseISODateRejectsGarbage(t *testing.T) {
	if _, err := ParseISODate("2026-13-01"); err == nil {
		t.Error("month 13 accepted")
	}
	if _, err := ParseISODate("16.12.2026"); err == nil {
		t.Error("non-ISO format accepted")
	}
}

func TestZoneOfFallsBack(t *testing.T) {
	if got := ZoneOf("Mars/Olympus", "Europe/Moscow").String(); got != "Europe/Moscow" {
		t.Errorf("fallback zone = %q", got)
	}
	if got := ZoneOf("Asia/Kolkata", "Europe/Moscow").String(); got != "Asia/Kolkata" {
		t.Errorf("stored zone = %q", got)
	}
}

func TestShiftDaysCrossesMonths(t *testing.T) {
	got, err := ShiftDays("2026-12-01", -1)
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026-11-30" {
		t.Errorf("ShiftDays = %q", got)
	}
}

func TestParseZone(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"Asia/Kolkata", "Asia/Kolkata", false},
		{"Europe/Moscow", "Europe/Moscow", false},
		{"UTC", "UTC", false},
		{"Local", "", true},
		{"europe/moscow", "", true}, // macOS would resolve this, Linux would not
		{"Mars/Olympus", "", true},
		{"", "", true},
	}
	for _, tc := range cases {
		got, err := ParseZone(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseZone(%q) = %q, want an error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseZone(%q): %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseZone(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
