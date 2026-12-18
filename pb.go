package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Metrics are the six sadhana columns, in the order the card shows them.
// Names match pb_hooks/public-sadhana.pb.js one for one: the bot never invents
// a column and never sends a subset — POST writes all six (” = empty).
var Metrics = []string{
	"wake_up_time",
	"japa_rounds",
	"rounds_completed_time",
	"reading_minutes",
	"lecture_minutes",
	"sleep_time",
}

// Values is one day's six metrics. Missing keys read as "" so rendering never
// has to distinguish "absent" from "empty".
type Values map[string]string

// Link is one telegram_links record: the bot state for one participant.
type Link struct {
	ID                 string `json:"id,omitempty"`
	User               string `json:"user,omitempty"`
	TelegramID         string `json:"telegram_id,omitempty"`
	TelegramUsername   string `json:"telegram_username,omitempty"`
	Tz                 string `json:"tz,omitempty"`
	InactivityDays     int    `json:"inactivity_days"`
	LastInactivityPing string `json:"last_inactivity_ping,omitempty"`
	CardMessageID      string `json:"card_message_id,omitempty"`
	CardDate           string `json:"card_date,omitempty"`
	Created            string `json:"created,omitempty"`
}

// LinkCode is one pending /start code (15 minutes, one per account).
type LinkCode struct {
	ID      string `json:"id,omitempty"`
	Code    string `json:"code"`
	User    string `json:"user"`
	Expires string `json:"expires,omitempty"`
}

// errAccountLinked means telegram_links.user is already taken by another Telegram.
var errAccountLinked = errors.New("account already linked to another telegram")

// pbError is a non-2xx PocketBase answer; callers branch on Status.
type pbError struct {
	Status int
	Body   string
}

func (e *pbError) Error() string {
	return fmt.Sprintf("pocketbase %d: %s", e.Status, e.Body)
}

// Client talks to PocketBase. Superuser requests read the bot state
// (telegram_links, telegram_link_codes, the last filled day); sadhana reads
// and writes are impersonated as the participant, so authz stays the only
// source of truth for sadhana permissions.
type Client struct {
	cfg Config
	hc  *http.Client

	mu       sync.Mutex
	superTok string
	userTok  map[string]cachedToken
}

type cachedToken struct {
	token   string
	expires time.Time
}

// NewClient keeps the http.Client injectable so tests can point at httptest.
func NewClient(cfg Config, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{cfg: cfg, hc: hc, userTok: map[string]cachedToken{}}
}

func (c *Client) do(ctx context.Context, method, path string, body any, token string) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.PBURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("accept", "application/json")
	if body != nil {
		req.Header.Set("content-type", "application/json")
	}
	if token != "" {
		req.Header.Set("authorization", token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, &pbError{Status: resp.StatusCode, Body: strings.TrimSpace(string(data))}
	}
	return data, nil
}

// superToken returns the cached superuser token, authenticating when needed.
// force drops the cache: it is what a 401 triggers.
func (c *Client) superToken(ctx context.Context, force bool) (string, error) {
	c.mu.Lock()
	token := c.superTok
	c.mu.Unlock()
	if token != "" && !force {
		return token, nil
	}

	data, err := c.do(ctx, http.MethodPost, "/api/collections/_superusers/auth-with-password", map[string]string{
		"identity": c.cfg.SuperEmail,
		"password": c.cfg.SuperPass,
	}, "")
	if err != nil {
		return "", fmt.Errorf("superuser auth: %w", err)
	}
	var answer struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return "", err
	}
	if answer.Token == "" {
		return "", fmt.Errorf("superuser auth: empty token")
	}
	c.mu.Lock()
	c.superTok = answer.Token
	c.mu.Unlock()
	return answer.Token, nil
}

// doSuper runs one superuser request and retries once after a 401 (expired
// token): re-authenticate, then repeat the same call.
func (c *Client) doSuper(ctx context.Context, method, path string, body any) ([]byte, error) {
	token, err := c.superToken(ctx, false)
	if err != nil {
		return nil, err
	}
	data, err := c.do(ctx, method, path, body, token)
	if isUnauthorized(err) {
		if token, err = c.superToken(ctx, true); err != nil {
			return nil, err
		}
		return c.do(ctx, method, path, body, token)
	}
	return data, err
}

// impersonate mints a short-lived participant token; the bot writes sadhana
// as the person, so authz.canWriteSadhana sees the real actor.
func (c *Client) impersonate(ctx context.Context, userID string, force bool) (string, error) {
	c.mu.Lock()
	cached, ok := c.userTok[userID]
	c.mu.Unlock()
	if ok && !force && time.Now().Before(cached.expires) {
		return cached.token, nil
	}

	data, err := c.doSuper(ctx, http.MethodPost,
		"/api/collections/users/impersonate/"+url.PathEscape(userID),
		map[string]int{"duration": 300})
	if err != nil {
		return "", fmt.Errorf("impersonate %s: %w", userID, err)
	}
	var answer struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return "", err
	}
	if answer.Token == "" {
		return "", fmt.Errorf("impersonate %s: empty token", userID)
	}
	c.mu.Lock()
	c.userTok[userID] = cachedToken{token: answer.Token, expires: time.Now().Add(240 * time.Second)}
	c.mu.Unlock()
	return answer.Token, nil
}

// doUser runs one request as the participant and retries once after a 401.
func (c *Client) doUser(ctx context.Context, userID, method, path string, body any) ([]byte, error) {
	token, err := c.impersonate(ctx, userID, false)
	if err != nil {
		return nil, err
	}
	data, err := c.do(ctx, method, path, body, token)
	if isUnauthorized(err) {
		if token, err = c.impersonate(ctx, userID, true); err != nil {
			return nil, err
		}
		return c.do(ctx, method, path, body, token)
	}
	return data, err
}

func isUnauthorized(err error) bool {
	var pb *pbError
	return errors.As(err, &pb) && pb.Status == http.StatusUnauthorized
}

// --- telegram_links -------------------------------------------------------

// filterQuote keeps a value safe inside a PocketBase `field = 'value'` filter.
func filterQuote(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `'`, `\'`)
}

type listResponse struct {
	Page       int               `json:"page"`
	PerPage    int               `json:"perPage"`
	TotalItems int               `json:"totalItems"`
	Items      []json.RawMessage `json:"items"`
}

func (c *Client) listRecords(ctx context.Context, collection, filter, sort string, perPage int) ([]json.RawMessage, error) {
	query := url.Values{}
	query.Set("perPage", fmt.Sprint(perPage))
	query.Set("page", "1")
	if filter != "" {
		query.Set("filter", filter)
	}
	if sort != "" {
		query.Set("sort", sort)
	}
	data, err := c.doSuper(ctx, http.MethodGet,
		"/api/collections/"+collection+"/records?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var answer listResponse
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, err
	}
	return answer.Items, nil
}

// FindLinkByTelegramID returns nil, nil when nobody linked this Telegram id.
func (c *Client) FindLinkByTelegramID(ctx context.Context, telegramID string) (*Link, error) {
	items, err := c.listRecords(ctx, "telegram_links",
		fmt.Sprintf("telegram_id = '%s'", filterQuote(telegramID)), "", 1)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	var link Link
	if err := json.Unmarshal(items[0], &link); err != nil {
		return nil, err
	}
	return &link, nil
}

func (c *Client) CreateLink(ctx context.Context, link Link) (*Link, error) {
	data, err := c.doSuper(ctx, http.MethodPost, "/api/collections/telegram_links/records", link)
	if err != nil {
		if isUniqueFieldError(err, "user") {
			return nil, errAccountLinked
		}
		return nil, err
	}
	var created Link
	if err := json.Unmarshal(data, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

func (c *Client) UpdateLink(ctx context.Context, id string, fields map[string]any) error {
	_, err := c.doSuper(ctx, http.MethodPatch,
		"/api/collections/telegram_links/records/"+url.PathEscape(id), fields)
	return err
}

func (c *Client) DeleteLink(ctx context.Context, id string) error {
	_, err := c.doSuper(ctx, http.MethodDelete,
		"/api/collections/telegram_links/records/"+url.PathEscape(id), nil)
	return err
}

// ListLinks pages through every link; the inactivity check needs all of them.
func (c *Client) ListLinks(ctx context.Context) ([]Link, error) {
	var links []Link
	for page := 1; page <= 100; page++ {
		query := url.Values{}
		query.Set("perPage", "200")
		query.Set("page", fmt.Sprint(page))
		query.Set("sort", "created")
		data, err := c.doSuper(ctx, http.MethodGet,
			"/api/collections/telegram_links/records?"+query.Encode(), nil)
		if err != nil {
			return nil, err
		}
		var answer listResponse
		if err := json.Unmarshal(data, &answer); err != nil {
			return nil, err
		}
		for _, raw := range answer.Items {
			var link Link
			if err := json.Unmarshal(raw, &link); err != nil {
				return nil, err
			}
			links = append(links, link)
		}
		if len(answer.Items) < 200 {
			break
		}
	}
	return links, nil
}

// isUniqueFieldError reports whether PocketBase rejected a record because the
// given field violated its unique index.
func isUniqueFieldError(err error, fieldName string) bool {
	var pb *pbError
	if !errors.As(err, &pb) || pb.Status != http.StatusBadRequest {
		return false
	}
	var payload struct {
		Data map[string]struct {
			Code string `json:"code"`
		} `json:"data"`
	}
	if json.Unmarshal([]byte(pb.Body), &payload) != nil {
		return false
	}
	field, ok := payload.Data[fieldName]
	return ok && field.Code == "validation_not_unique"
}

// --- telegram_link_codes --------------------------------------------------

func (c *Client) FindCode(ctx context.Context, code string) (*LinkCode, error) {
	items, err := c.listRecords(ctx, "telegram_link_codes",
		fmt.Sprintf("code = '%s'", filterQuote(code)), "", 1)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	var linkCode LinkCode
	if err := json.Unmarshal(items[0], &linkCode); err != nil {
		return nil, err
	}
	return &linkCode, nil
}

func (c *Client) DeleteCode(ctx context.Context, id string) error {
	_, err := c.doSuper(ctx, http.MethodDelete,
		"/api/collections/telegram_link_codes/records/"+url.PathEscape(id), nil)
	return err
}

// --- sadhana --------------------------------------------------------------

// LastFilledDate is the newest date whose row has at least one metric filled;
// "" when the participant never filled anything. Read as superuser: this is
// bot bookkeeping, not a sadhana read on somebody's behalf. Pages through
// every row so a long run of empty newer dates cannot hide an older entry.
func (c *Client) LastFilledDate(ctx context.Context, userID string) (string, error) {
	for page := 1; page <= 100; page++ {
		query := url.Values{}
		query.Set("perPage", "200")
		query.Set("page", fmt.Sprint(page))
		query.Set("sort", "-date")
		query.Set("filter", fmt.Sprintf("user = '%s'", filterQuote(userID)))
		data, err := c.doSuper(ctx, http.MethodGet,
			"/api/collections/sadhana/records?"+query.Encode(), nil)
		if err != nil {
			return "", err
		}
		var answer listResponse
		if err := json.Unmarshal(data, &answer); err != nil {
			return "", err
		}
		for _, raw := range answer.Items {
			var row struct {
				Date string `json:"date"`
			}
			if err := json.Unmarshal(raw, &row); err != nil {
				return "", err
			}
			var fields map[string]any
			if err := json.Unmarshal(raw, &fields); err != nil {
				return "", err
			}
			for _, metric := range Metrics {
				if value, ok := fields[metric].(string); ok && value != "" {
					return row.Date, nil
				}
			}
		}
		if len(answer.Items) < 200 {
			break
		}
	}
	return "", nil
}

// ReadDay reads one day of the participant's own sadhana through the public
// hook, impersonated: the row is exactly what the portal would show him.
func (c *Client) ReadDay(ctx context.Context, userID, date string) (Values, error) {
	values := Values{}
	for _, metric := range Metrics {
		values[metric] = ""
	}
	if len(date) < 7 {
		return values, fmt.Errorf("invalid date %q", date)
	}
	data, err := c.doUser(ctx, userID, http.MethodGet,
		"/api/public/sadhana?month="+url.QueryEscape(date[:7]), nil)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, err
	}
	for _, item := range answer.Items {
		// The public hook is role-filtered, not own-only: a guru or a
		// same-gender participant receives other people's rows too.
		if itemUser, _ := item["user"].(string); itemUser != userID {
			continue
		}
		if itemDate, _ := item["date"].(string); itemDate != date {
			continue
		}
		for _, metric := range Metrics {
			if value, ok := item[metric].(string); ok {
				values[metric] = value
			}
		}
	}
	return values, nil
}

// SaveDay writes one metric and keeps the other five: POST /api/public/sadhana
// replaces the whole row, so the current row is read first and merged.
func (c *Client) SaveDay(ctx context.Context, userID, date, metric, value string) error {
	known := false
	for _, name := range Metrics {
		if name == metric {
			known = true
			break
		}
	}
	if !known {
		return fmt.Errorf("unknown metric %q", metric)
	}
	values, err := c.ReadDay(ctx, userID, date)
	if err != nil {
		return err
	}
	values[metric] = value

	body := map[string]string{"date": date}
	for _, name := range Metrics {
		body[name] = values[name]
	}
	_, err = c.doUser(ctx, userID, http.MethodPost, "/api/public/sadhana", body)
	return err
}
