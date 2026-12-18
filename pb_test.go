package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewClient(Config{
		PBURL:      server.URL,
		SuperEmail: "root@test.local",
		SuperPass:  "secret",
		DefaultTZ:  "Europe/Moscow",
	}, server.Client())
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, body any) {
	t.Helper()
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

// mux serves the four PocketBase endpoints the client uses in this task.
func linkMux(t *testing.T, items []map[string]any) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "super-token"})
	})
	mux.HandleFunc("/api/collections/telegram_links/records", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("authorization") != "super-token" {
			writeJSON(t, w, 401, map[string]string{"message": "unauthorized"})
			return
		}
		writeJSON(t, w, 200, map[string]any{"page": 1, "perPage": 200, "totalItems": len(items), "items": items})
	})
	return mux
}

func TestFindLinkByTelegramIDReturnsNilWhenAbsent(t *testing.T) {
	client := testClient(t, linkMux(t, nil))
	link, err := client.FindLinkByTelegramID(context.Background(), "777")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if link != nil {
		t.Fatalf("link = %+v, want nil", link)
	}
}

func TestFindLinkByTelegramIDDecodesRecord(t *testing.T) {
	client := testClient(t, linkMux(t, []map[string]any{{
		"id": "l1", "user": "u1", "telegram_id": "777", "telegram_username": "vasya",
		"tz": "Asia/Kolkata", "inactivity_days": 14, "card_date": "2026-12-16",
	}}))
	link, err := client.FindLinkByTelegramID(context.Background(), "777")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if link == nil {
		t.Fatal("want a link")
	}
	if link.Tz != "Asia/Kolkata" || link.InactivityDays != 14 || link.User != "u1" {
		t.Errorf("decoded link = %+v", link)
	}
}

func TestFindLinkRefreshesExpiredSuperuserToken(t *testing.T) {
	authCalls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		authCalls++
		writeJSON(t, w, 200, map[string]string{"token": "token-" + string(rune('0'+authCalls))})
	})
	mux.HandleFunc("/api/collections/telegram_links/records", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("authorization") == "token-1" {
			writeJSON(t, w, 401, map[string]string{"message": "unauthorized"})
			return
		}
		writeJSON(t, w, 200, map[string]any{"page": 1, "items": []any{}})
	})
	client := testClient(t, mux)
	if _, err := client.FindLinkByTelegramID(context.Background(), "777"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if authCalls != 2 {
		t.Errorf("auth calls = %d, want 2 (initial + refresh)", authCalls)
	}
}

func TestSaveDayMergesTheOtherMetrics(t *testing.T) {
	var posted map[string]string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "super-token"})
	})
	mux.HandleFunc("/api/collections/users/impersonate/u1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("impersonate method = %s", r.Method)
		}
		writeJSON(t, w, 200, map[string]string{"token": "user-token"})
	})
	mux.HandleFunc("/api/public/sadhana", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("authorization") != "user-token" {
			writeJSON(t, w, 401, map[string]string{"message": "unauthorized"})
			return
		}
		switch r.Method {
		case http.MethodGet:
			if month := r.URL.Query().Get("month"); month != "2026-12" {
				t.Errorf("month = %q", month)
			}
			writeJSON(t, w, 200, map[string]any{"items": []map[string]any{{
				"user": "u1",
				"date": "2026-12-16", "wake_up_time": "06:00", "japa_rounds": "5",
				"rounds_completed_time": "09:30", "reading_minutes": "45",
				"lecture_minutes": "20", "sleep_time": "22:40",
			}}})
		case http.MethodPost:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
				return
			}
			if err := json.Unmarshal(body, &posted); err != nil {
				t.Errorf("decode body: %v", err)
				return
			}
			writeJSON(t, w, 200, map[string]any{"id": "s1"})
		default:
			t.Errorf("method = %s", r.Method)
		}
	})

	client := testClient(t, mux)
	if err := client.SaveDay(context.Background(), "u1", "2026-12-16", "japa_rounds", "12"); err != nil {
		t.Fatalf("SaveDay: %v", err)
	}

	if posted["japa_rounds"] != "12" {
		t.Errorf("japa_rounds = %q, want 12", posted["japa_rounds"])
	}
	if posted["reading_minutes"] != "45" || posted["wake_up_time"] != "06:00" || posted["sleep_time"] != "22:40" {
		t.Errorf("other metrics were not preserved: %v", posted)
	}
	if posted["date"] != "2026-12-16" {
		t.Errorf("date = %q", posted["date"])
	}
	if len(posted) != 7 {
		t.Errorf("posted %d fields, want date + 6 metrics: %v", len(posted), posted)
	}
}

func TestSaveDayRejectsUnknownMetric(t *testing.T) {
	client := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("no request expected, got %s %s", r.Method, r.URL.Path)
	}))
	if err := client.SaveDay(context.Background(), "u1", "2026-12-16", "coffee", "2"); err == nil {
		t.Fatal("want an error for an unknown metric")
	}
}

func TestReadDayIgnoresAnotherUsersRow(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "super-token"})
	})
	mux.HandleFunc("/api/collections/users/impersonate/u1", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "user-token"})
	})
	mux.HandleFunc("/api/public/sadhana", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]any{"items": []map[string]any{
			{"user": "u2", "date": "2026-12-16", "japa_rounds": "99", "reading_minutes": "100"},
			{"user": "u1", "date": "2026-12-16", "japa_rounds": "5", "reading_minutes": "45"},
		}})
	})
	client := testClient(t, mux)
	values, err := client.ReadDay(context.Background(), "u1", "2026-12-16")
	if err != nil {
		t.Fatalf("ReadDay: %v", err)
	}
	if values["japa_rounds"] != "5" || values["reading_minutes"] != "45" {
		t.Errorf("values = %v, foreign user's row leaked in", values)
	}
}

func TestSaveDayIgnoresAnotherUsersRow(t *testing.T) {
	var posted map[string]string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "super-token"})
	})
	mux.HandleFunc("/api/collections/users/impersonate/u1", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "user-token"})
	})
	mux.HandleFunc("/api/public/sadhana", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(t, w, 200, map[string]any{"items": []map[string]any{
				{"user": "u2", "date": "2026-12-16", "japa_rounds": "99", "reading_minutes": "100"},
				{"user": "u1", "date": "2026-12-16", "japa_rounds": "5", "reading_minutes": "45"},
			}})
		case http.MethodPost:
			body, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(body, &posted); err != nil {
				t.Errorf("decode body: %v", err)
			}
			writeJSON(t, w, 200, map[string]any{"id": "s1"})
		}
	})
	client := testClient(t, mux)
	if err := client.SaveDay(context.Background(), "u1", "2026-12-16", "japa_rounds", "12"); err != nil {
		t.Fatalf("SaveDay: %v", err)
	}
	if posted["reading_minutes"] != "45" {
		t.Errorf("reading_minutes = %q, foreign user's value was merged", posted["reading_minutes"])
	}
}

func TestLastFilledDateSkipsEmptyRows(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "super-token"})
	})
	mux.HandleFunc("/api/collections/sadhana/records", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("sort"); got != "-date" {
			t.Errorf("sort = %q", got)
		}
		writeJSON(t, w, 200, map[string]any{"page": 1, "items": []map[string]any{
			{"date": "2026-12-16", "japa_rounds": "", "reading_minutes": ""},
			{"date": "2026-12-10", "japa_rounds": "16", "reading_minutes": ""},
			{"date": "2026-12-09", "japa_rounds": "4", "reading_minutes": "10"},
		}})
	})
	client := testClient(t, mux)
	got, err := client.LastFilledDate(context.Background(), "u1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "2026-12-10" {
		t.Errorf("LastFilledDate = %q, want 2026-12-10", got)
	}
}

func TestLastFilledDatePagesBeyondTheFirstPage(t *testing.T) {
	page1 := make([]map[string]any, 200)
	for i := range page1 {
		page1[i] = map[string]any{"date": "2026-12-16", "japa_rounds": ""}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "super-token"})
	})
	mux.HandleFunc("/api/collections/sadhana/records", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			writeJSON(t, w, 200, map[string]any{"page": 1, "items": page1})
			return
		}
		writeJSON(t, w, 200, map[string]any{"page": 2, "items": []map[string]any{
			{"date": "2026-10-01", "japa_rounds": "16"},
		}})
	})
	client := testClient(t, mux)
	got, err := client.LastFilledDate(context.Background(), "u1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "2026-10-01" {
		t.Errorf("LastFilledDate = %q, want 2026-10-01 from page 2", got)
	}
}
