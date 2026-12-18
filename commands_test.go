package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type tgCall struct {
	method string
	body   map[string]any
}

type fakeTG struct {
	mu      sync.Mutex
	calls   []tgCall
	editErr string
	nextID  int
}

func (f *fakeTG) handler(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	var decoded map[string]any
	if strings.HasPrefix(r.Header.Get("content-type"), "multipart/") {
		_ = r.ParseMultipartForm(1 << 20)
		decoded = map[string]any{}
		for k, v := range r.MultipartForm.Value {
			if len(v) > 0 {
				decoded[k] = v[0]
			}
		}
	} else {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &decoded)
	}
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	f.mu.Lock()
	f.calls = append(f.calls, tgCall{method: method, body: decoded})
	f.mu.Unlock()

	switch method {
	case "sendMessage":
		f.mu.Lock()
		f.nextID++
		id := f.nextID
		f.mu.Unlock()
		chat, _ := decoded["chat_id"].(float64)
		writeJSON(t, w, 200, map[string]any{"ok": true, "result": map[string]any{
			"message_id": id,
			"chat":       map[string]any{"id": int64(chat), "type": "private"},
		}})
	case "editMessageText":
		f.mu.Lock()
		editErr := f.editErr
		f.mu.Unlock()
		if editErr != "" {
			writeJSON(t, w, 400, map[string]any{"ok": false, "error_code": 400, "description": editErr})
			return
		}
		writeJSON(t, w, 200, map[string]any{"ok": true, "result": map[string]any{"message_id": 1}})
	default:
		writeJSON(t, w, 200, map[string]any{"ok": true, "result": true})
	}
}

func (f *fakeTG) callsOf(method string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for _, c := range f.calls {
		if c.method == method {
			out = append(out, c.body)
		}
	}
	return out
}

func newTestBot(t *testing.T, tg *fakeTG) (*bot.Bot, func()) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { tg.handler(t, w, r) }))
	t.Cleanup(server.Close)
	b, err := bot.New("test-token",
		bot.WithServerURL(server.URL),
		bot.WithSkipGetMe(),
		bot.WithNotAsyncHandlers(),
	)
	if err != nil {
		t.Fatalf("bot.New: %v", err)
	}
	return b, server.Close
}

type fakePB struct {
	mu            sync.Mutex
	link          *Link
	code          *LinkCode
	createErrBody string
	cardPatches   []map[string]any
	deletedCodes  []string
	sadhanaItems  []map[string]any
	posted        []map[string]string
}

func (f *fakePB) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/collections/_superusers/auth-with-password", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "super-token"})
	})
	mux.HandleFunc("/api/collections/users/impersonate/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]string{"token": "user-token"})
	})
	mux.HandleFunc("/api/collections/telegram_links/records", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			items := []any{}
			if f.link != nil {
				items = append(items, f.link)
			}
			writeJSON(t, w, 200, map[string]any{"page": 1, "items": items})
		case http.MethodPost:
			if f.createErrBody != "" {
				w.Header().Set("content-type", "application/json")
				w.WriteHeader(400)
				_, _ = w.Write([]byte(f.createErrBody))
				return
			}
			body, _ := io.ReadAll(r.Body)
			var link Link
			_ = json.Unmarshal(body, &link)
			link.ID = "new-link"
			writeJSON(t, w, 200, link)
		}
	})
	mux.HandleFunc("/api/collections/telegram_links/records/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		var patch map[string]any
		_ = json.Unmarshal(body, &patch)
		f.cardPatches = append(f.cardPatches, patch)
		writeJSON(t, w, 200, map[string]any{"id": "l1"})
	})
	mux.HandleFunc("/api/collections/telegram_link_codes/records", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		items := []any{}
		filter := r.URL.Query().Get("filter")
		if f.code != nil && strings.Contains(filter, f.code.Code) {
			items = append(items, f.code)
		}
		writeJSON(t, w, 200, map[string]any{"page": 1, "items": items})
	})
	mux.HandleFunc("/api/collections/telegram_link_codes/records/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Method == http.MethodDelete {
			f.deletedCodes = append(f.deletedCodes, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		}
		writeJSON(t, w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/public/sadhana", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			writeJSON(t, w, 200, map[string]any{"items": f.sadhanaItems})
		case http.MethodPost:
			body, _ := io.ReadAll(r.Body)
			var posted map[string]string
			_ = json.Unmarshal(body, &posted)
			f.posted = append(f.posted, posted)
			writeJSON(t, w, 200, map[string]any{"id": "s1"})
		}
	})
	return mux
}

func newTestApp(t *testing.T, pb *fakePB) (*app, *fakeTG, *bot.Bot) {
	t.Helper()
	pbServer := httptest.NewServer(pb.handler(t))
	t.Cleanup(pbServer.Close)
	client := NewClient(Config{
		PBURL:      pbServer.URL,
		SuperEmail: "root@test.local",
		SuperPass:  "secret",
		DefaultTZ:  "Europe/Moscow",
	}, pbServer.Client())
	tg := &fakeTG{}
	b, _ := newTestBot(t, tg)
	application := &app{
		cfg:     Config{DefaultTZ: "Europe/Moscow"},
		client:  client,
		pending: NewPendingStore(),
	}
	return application, tg, b
}

func privateUpdate(text string) *models.Update {
	return &models.Update{Message: &models.Message{
		Text: text,
		Chat: models.Chat{ID: 42, Type: models.ChatTypePrivate},
		From: &models.User{ID: 777, Username: "vasya"},
	}}
}

func futureCode(code, user string) *LinkCode {
	return &LinkCode{
		ID:      "c1",
		Code:    code,
		User:    user,
		Expires: time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
	}
}

func TestOnTodayClearsPending(t *testing.T) {
	pb := &fakePB{link: &Link{ID: "l1", User: "u1", TelegramID: "777", Tz: "Europe/Moscow"}}
	application, _, b := newTestApp(t, pb)
	application.pending.Set(42, Pending{Metric: "japa_rounds", Date: "2026-12-17", Expires: time.Now().Add(PendingTTL)})

	application.onToday(context.Background(), b, privateUpdate("/today"))
	if _, ok := application.pending.Take(42, time.Now()); ok {
		t.Error("pending field survived /today")
	}
}

func TestShowCardTreatsMessageNotModifiedAsSuccess(t *testing.T) {
	moscow, _ := time.LoadLocation("Europe/Moscow")
	today := LocalDate(time.Now(), moscow)
	pb := &fakePB{
		link: &Link{ID: "l1", User: "u1", TelegramID: "777", Tz: "Europe/Moscow", CardMessageID: "100", CardDate: today},
		sadhanaItems: []map[string]any{{
			"user": "u1", "date": today, "japa_rounds": "5",
		}},
	}
	application, tg, b := newTestApp(t, pb)
	tg.editErr = "Bad Request: message is not modified: specified new message content and reply markup are exactly the same"

	application.onToday(context.Background(), b, privateUpdate("/today"))
	if sent := tg.callsOf("sendMessage"); len(sent) != 0 {
		t.Errorf("sent %d new cards after 'message is not modified', want 0", len(sent))
	}
	if edits := tg.callsOf("editMessageText"); len(edits) != 1 {
		t.Errorf("edit calls = %d, want 1", len(edits))
	}
	if len(pb.cardPatches) != 0 {
		t.Errorf("card id was rewritten after a no-op edit: %v", pb.cardPatches)
	}
}

func TestOnStartLinkedWithCodeForOtherAccountRepliesConflict(t *testing.T) {
	pb := &fakePB{
		link: &Link{ID: "l1", User: "u2", TelegramID: "777", Tz: "Europe/Moscow"},
		code: futureCode("abc123def456", "u1"),
	}
	application, tg, b := newTestApp(t, pb)

	application.onStart(context.Background(), b, privateUpdate("/start abc123def456"))
	sent := tg.callsOf("sendMessage")
	if len(sent) != 1 || sent[0]["text"] != msgConflict {
		t.Fatalf("sent = %v, want %q", sent, msgConflict)
	}
	if len(pb.deletedCodes) != 0 {
		t.Errorf("foreign code was deleted: %v", pb.deletedCodes)
	}
}

func TestOnStartLinkedWithCodeForSameAccountConsumesCode(t *testing.T) {
	pb := &fakePB{
		link:         &Link{ID: "l1", User: "u1", TelegramID: "777", Tz: "Europe/Moscow"},
		code:         futureCode("abc123def456", "u1"),
		sadhanaItems: []map[string]any{},
	}
	application, tg, b := newTestApp(t, pb)

	application.onStart(context.Background(), b, privateUpdate("/start abc123def456"))
	if len(pb.deletedCodes) != 1 || pb.deletedCodes[0] != "c1" {
		t.Errorf("deleted codes = %v, want [c1]", pb.deletedCodes)
	}
	sent := tg.callsOf("sendMessage")
	if len(sent) == 0 || sent[0]["text"] == msgConflict {
		t.Errorf("sent = %v, want a card", sent)
	}
}

func TestOnStartAccountAlreadyLinkedInPortal(t *testing.T) {
	pb := &fakePB{
		code:          futureCode("abc123def456", "u1"),
		createErrBody: `{"status":400,"message":"Failed to create record.","data":{"user":{"code":"validation_not_unique","message":"The value must be unique."}}}`,
	}
	application, tg, b := newTestApp(t, pb)

	application.onStart(context.Background(), b, privateUpdate("/start abc123def456"))
	sent := tg.callsOf("sendMessage")
	if len(sent) != 1 || sent[0]["text"] != msgAccountLinked {
		t.Fatalf("sent = %v, want %q", sent, msgAccountLinked)
	}
}

func TestHandlersIgnoreGroupChats(t *testing.T) {
	pb := &fakePB{link: &Link{ID: "l1", User: "u1", TelegramID: "777", Tz: "Europe/Moscow"}}
	application, tg, b := newTestApp(t, pb)
	update := privateUpdate("/today")
	update.Message.Chat.Type = models.ChatTypeGroup

	application.onToday(context.Background(), b, update)
	sent := tg.callsOf("sendMessage")
	if len(tg.callsOf("editMessageText")) != 0 || len(sent) > 1 {
		t.Errorf("handler posted card data in a group chat: %v", sent)
	}
	if len(sent) == 1 && sent[0]["text"] != msgPrivateOnly {
		t.Errorf("group reply = %v, want %q", sent[0]["text"], msgPrivateOnly)
	}
}

func TestUnknownCallbackIsAnswered(t *testing.T) {
	pb := &fakePB{}
	application, tg, b := newTestApp(t, pb)
	update := &models.Update{CallbackQuery: &models.CallbackQuery{ID: "cb1", Data: "unknown"}}
	application.onUnknownCallback(context.Background(), b, update)
	if answered := tg.callsOf("answerCallbackQuery"); len(answered) != 1 {
		t.Errorf("answerCallbackQuery calls = %d, want 1", len(answered))
	}
}

func TestStaleCancelDoesNotClearNewerPending(t *testing.T) {
	pb := &fakePB{link: &Link{ID: "l1", User: "u1", TelegramID: "777", Tz: "Europe/Moscow"}}
	application, tg, b := newTestApp(t, pb)
	application.pending.Set(42, Pending{Metric: "japa_rounds", Date: "2026-12-18", Expires: time.Now().Add(PendingTTL)})

	// A cancel button from an older question: same chat, different field/date.
	update := &models.Update{CallbackQuery: &models.CallbackQuery{
		ID:   "cb-old",
		Data: "x:reading_minutes:2026-12-17",
		From: models.User{ID: 777},
		Message: models.MaybeInaccessibleMessage{Message: &models.Message{
			ID:   10,
			Chat: models.Chat{ID: 42, Type: models.ChatTypePrivate},
		}},
	}}
	application.onCancel(context.Background(), b, update)
	if _, ok := application.pending.Take(42, time.Now()); !ok {
		t.Error("stale cancel cleared the newer pending field")
	}
	if len(tg.callsOf("answerCallbackQuery")) != 1 {
		t.Error("stale cancel did not answer its callback")
	}
}

func TestCurrentCancelClearsPending(t *testing.T) {
	pb := &fakePB{link: &Link{ID: "l1", User: "u1", TelegramID: "777", Tz: "Europe/Moscow"}}
	application, _, b := newTestApp(t, pb)
	application.pending.Set(42, Pending{Metric: "japa_rounds", Date: "2026-12-18", Expires: time.Now().Add(PendingTTL)})
	update := &models.Update{CallbackQuery: &models.CallbackQuery{
		ID:   "cb-now",
		Data: "x:japa_rounds:2026-12-18",
		From: models.User{ID: 777},
		Message: models.MaybeInaccessibleMessage{Message: &models.Message{
			ID:   10,
			Chat: models.Chat{ID: 42, Type: models.ChatTypePrivate},
		}},
	}}
	application.onCancel(context.Background(), b, update)
	if _, ok := application.pending.Take(42, time.Now()); ok {
		t.Error("matching cancel did not clear pending")
	}
}

func TestRefreshCardKeepsTimezoneFooter(t *testing.T) {
	moscow, _ := time.LoadLocation("Europe/Moscow")
	today := LocalDate(time.Now(), moscow)
	pb := &fakePB{
		link: &Link{ID: "l1", User: "u1", TelegramID: "777", Tz: "Europe/Moscow", CardMessageID: "100", CardDate: today},
		sadhanaItems: []map[string]any{{
			"user": "u1", "date": today, "japa_rounds": "5",
		}},
	}
	application, tg, b := newTestApp(t, pb)
	application.onToday(context.Background(), b, privateUpdate("/today"))
	edits := tg.callsOf("editMessageText")
	if len(edits) != 1 {
		t.Fatalf("edit calls = %d, want 1", len(edits))
	}
	text, _ := edits[0]["text"].(string)
	if !strings.Contains(text, "Часовой пояс: Europe/Moscow") {
		t.Errorf("card text lost timezone footer: %q", text)
	}
}

func TestNewFieldEditsOldQuestionToCancelled(t *testing.T) {
	pb := &fakePB{link: &Link{ID: "l1", User: "u1", TelegramID: "777", Tz: "Europe/Moscow"}}
	application, tg, b := newTestApp(t, pb)
	callback := func(data string) *models.Update {
		return &models.Update{CallbackQuery: &models.CallbackQuery{
			ID:   "cb-" + data,
			Data: data,
			From: models.User{ID: 777},
			Message: models.MaybeInaccessibleMessage{Message: &models.Message{
				ID:   10,
				Chat: models.Chat{ID: 42, Type: models.ChatTypePrivate},
			}},
		}}
	}
	application.onField(context.Background(), b, callback("f:japa_rounds:2026-12-18"))
	application.onField(context.Background(), b, callback("f:reading_minutes:2026-12-18"))

	edits := tg.callsOf("editMessageText")
	if len(edits) != 1 {
		t.Fatalf("edit calls = %d, want 1 old question edited", len(edits))
	}
	if edits[0]["text"] != msgCancelled {
		t.Errorf("old question text = %v, want %q", edits[0]["text"], msgCancelled)
	}
	if got := fmt.Sprint(edits[0]["message_id"]); got != "1" {
		t.Errorf("edited message_id = %v, want 1", edits[0]["message_id"])
	}
	pending, ok := application.pending.Take(42, time.Now())
	if !ok || pending.Metric != "reading_minutes" {
		t.Fatalf("pending = %+v, ok=%v, want reading_minutes", pending, ok)
	}
}
