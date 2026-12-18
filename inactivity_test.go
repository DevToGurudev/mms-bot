package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"
)

func TestShouldPing(t *testing.T) {
	base := PingInput{
		LastFilledDate: "",
		LinkedDate:     "2026-12-01",
		LastPingDate:   "",
		Today:          "2026-12-08",
		Days:           7,
	}
	if !ShouldPing(base) {
		t.Error("7 days after linking must ping")
	}
	if ShouldPing(PingInput{LastFilledDate: base.LastFilledDate, LinkedDate: "2026-12-02", LastPingDate: base.LastPingDate, Today: base.Today, Days: 7}) {
		t.Error("6 days after linking must not ping")
	}
	if ShouldPing(PingInput{LastFilledDate: "2026-12-05", LinkedDate: base.LinkedDate, LastPingDate: base.LastPingDate, Today: base.Today, Days: 7}) {
		t.Error("filled 3 days ago must not ping, even if the link is old")
	}
	if ShouldPing(PingInput{LastFilledDate: base.LastFilledDate, LinkedDate: base.LinkedDate, LastPingDate: "2026-12-06", Today: base.Today, Days: 7}) {
		t.Error("pinged 2 days ago must not ping again")
	}
	if ShouldPing(PingInput{LastFilledDate: base.LastFilledDate, LinkedDate: base.LinkedDate, LastPingDate: base.LastPingDate, Today: base.Today, Days: 0}) {
		t.Error("0 disables the reminder")
	}
	if !ShouldPing(PingInput{LastFilledDate: base.LastFilledDate, LinkedDate: base.LinkedDate, LastPingDate: "2026-12-01", Today: base.Today, Days: 7}) {
		t.Error("pinged 7 days ago must ping again")
	}
	if ShouldPing(PingInput{LastFilledDate: "", LinkedDate: "", LastPingDate: "", Today: base.Today, Days: 7}) {
		t.Error("no reference date, no ping")
	}
}

func TestParseInactivityDays(t *testing.T) {
	cases := []struct {
		raw    string
		want   int
		wantOK bool
	}{
		{"14", 14, true},
		{"0", 0, true},
		{" 7 ", 7, true},
		{"365", 365, true},
		{"366", 0, false},
		{"-1", 0, false},
		{"7.5", 0, false},
		{"", 0, false},
		{"неделя", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseInactivityDays(tc.raw)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("ParseInactivityDays(%q) = %d,%v; want %d,%v", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestCheckInactivityPingsOnceAndRecordsTheDate(t *testing.T) {
	var patched map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "super-token"})
	})
	mux.HandleFunc("/api/collections/telegram_links/records", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]any{"page": 1, "items": []map[string]any{{
			"id": "l1", "user": "u1", "telegram_id": "777", "tz": "Europe/Moscow",
			"inactivity_days": 7, "last_inactivity_ping": "", "card_date": "",
			"created": "2026-12-01 10:00:00.000Z",
		}}})
	})
	mux.HandleFunc("/api/collections/telegram_links/records/l1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s", r.Method)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &patched); err != nil {
			t.Fatalf("decode patch: %v", err)
		}
		writeJSON(t, w, 200, map[string]any{"id": "l1"})
	})
	mux.HandleFunc("/api/collections/sadhana/records", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]any{"page": 1, "items": []any{}})
	})
	// The client caches tokens in the struct; a fresh one per test keeps the
	// fake server honest.
	server := httptest.NewServer(mux)
	defer server.Close()
	client := NewClient(Config{PBURL: server.URL, SuperEmail: "root@test.local", SuperPass: "secret", DefaultTZ: "Europe/Moscow"}, server.Client())

	var sentChat int64
	var sentText string
	sent := 0
	send := func(_ context.Context, chatID int64, text string) error {
		sent++
		sentChat = chatID
		sentText = text
		return nil
	}

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	if err := CheckInactivity(context.Background(), client, now, send); err != nil {
		t.Fatalf("CheckInactivity: %v", err)
	}
	if sent != 1 || sentChat != 777 {
		t.Fatalf("sent=%d chat=%d, want 1 and 777", sent, sentChat)
	}
	if sentText == "" || !regexp.MustCompile(`/today`).MatchString(sentText) {
		t.Errorf("ping text has no /today hint: %q", sentText)
	}
	if got, _ := patched["last_inactivity_ping"].(string); got != "2026-12-08" {
		t.Errorf("last_inactivity_ping = %q, want 2026-12-08", got)
	}
}

func TestLinkedDateUsesParticipantZone(t *testing.T) {
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	// PocketBase autodate: 22:30 UTC on Dec 1 is already Dec 2 in Kolkata.
	got := linkedDate("2026-12-01 22:30:00.000Z", kolkata)
	if got != "2026-12-02" {
		t.Errorf("linkedDate = %q, want 2026-12-02", got)
	}
	if got := linkedDate("2026-12-01T10:00:00Z", kolkata); got != "2026-12-01" {
		t.Errorf("RFC3339 linkedDate = %q, want 2026-12-01", got)
	}
	if got := linkedDate("garbage", kolkata); got != "garbage" {
		t.Errorf("fallback linkedDate = %q", got)
	}
}

func TestCheckInactivityRecordsAttemptWhenSendFails(t *testing.T) {
	var patched map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "super-token"})
	})
	mux.HandleFunc("/api/collections/telegram_links/records", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]any{"page": 1, "items": []map[string]any{{
			"id": "l1", "user": "u1", "telegram_id": "777", "tz": "Europe/Moscow",
			"inactivity_days": 7, "last_inactivity_ping": "", "created": "2026-12-01 10:00:00.000Z",
		}}})
	})
	mux.HandleFunc("/api/collections/telegram_links/records/l1", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &patched); err != nil {
			t.Errorf("decode patch: %v", err)
		}
		writeJSON(t, w, 200, map[string]any{"id": "l1"})
	})
	mux.HandleFunc("/api/collections/sadhana/records", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]any{"page": 1, "items": []any{}})
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := NewClient(Config{PBURL: server.URL, SuperEmail: "root@test.local", SuperPass: "secret", DefaultTZ: "Europe/Moscow"}, server.Client())

	send := func(context.Context, int64, string) error {
		return io.ErrUnexpectedEOF
	}
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	if err := CheckInactivity(context.Background(), client, now, send); err != nil {
		t.Fatalf("CheckInactivity: %v", err)
	}
	if got, _ := patched["last_inactivity_ping"].(string); got != "2026-12-08" {
		t.Errorf("last_inactivity_ping = %q, want 2026-12-08 even after a failed send", got)
	}
}
