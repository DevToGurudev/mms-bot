package main

import (
	"strings"
	"testing"
	"time"
)

func TestRenderCardShowsEveryField(t *testing.T) {
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	text := RenderCard(day, EmptyValues())

	if !strings.Contains(text, "Садхана · 16 декабря") {
		t.Errorf("header missing: %q", text)
	}
	for _, metric := range Metrics {
		if !strings.Contains(text, Labels[metric]) {
			t.Errorf("label %q missing from %q", Labels[metric], text)
		}
	}
}

func TestRenderCardShowsFilledAndEmptyValues(t *testing.T) {
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	text := RenderCard(day, Values{
		"wake_up_time":    "05:12",
		"japa_rounds":     "16",
		"reading_minutes": "45",
	})
	if !strings.Contains(text, "05:12") || !strings.Contains(text, "16") || !strings.Contains(text, "45") {
		t.Errorf("filled values missing: %q", text)
	}
	if !strings.Contains(text, "—") {
		t.Errorf("empty fields must render as a dash: %q", text)
	}
}

func TestRenderCardFormatsUnits(t *testing.T) {
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	text := RenderCard(day, Values{"reading_minutes": "45", "lecture_minutes": "20"})
	if !strings.Contains(text, "45 мин") || !strings.Contains(text, "20 мин") {
		t.Errorf("minutes are not labelled: %q", text)
	}
}

func TestCardKeyboardHasSixButtonsInTwoRows(t *testing.T) {
	markup := CardKeyboard("2026-12-16")
	if len(markup.InlineKeyboard) != 2 {
		t.Fatalf("rows = %d, want 2", len(markup.InlineKeyboard))
	}
	total := 0
	for _, row := range markup.InlineKeyboard {
		total += len(row)
	}
	if total != 6 {
		t.Errorf("buttons = %d, want 6", total)
	}
	found := false
	for _, row := range markup.InlineKeyboard {
		for _, button := range row {
			if button.CallbackData == "f:japa_rounds:2026-12-16" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("no button with f:japa_rounds:2026-12-16 in %+v", markup.InlineKeyboard)
	}
}
