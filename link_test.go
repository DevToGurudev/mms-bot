package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	link      *Link
	linkErr   error
	code      *LinkCode
	codeErr   error
	createErr error

	createCalls int
	created     *Link
	deletedCode string
	deletedLink string
}

func (f *fakeStore) FindLinkByTelegramID(context.Context, string) (*Link, error) {
	return f.link, f.linkErr
}

func (f *fakeStore) FindCode(context.Context, string) (*LinkCode, error) {
	return f.code, f.codeErr
}

func (f *fakeStore) CreateLink(_ context.Context, link Link) (*Link, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}
	f.created = &link
	link.ID = "new-link"
	return &link, nil
}

func (f *fakeStore) DeleteLink(_ context.Context, id string) error {
	f.deletedLink = id
	return nil
}

func (f *fakeStore) DeleteCode(_ context.Context, id string) error {
	f.deletedCode = id
	return nil
}

func testNow() time.Time {
	return time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
}

func validClaimInput() ClaimInput {
	return ClaimInput{
		Code:             "abc123",
		TelegramID:       "777",
		TelegramUsername: "vasya",
		DefaultTZ:        "Europe/Moscow",
	}
}

func validCode() *LinkCode {
	return &LinkCode{ID: "c1", Code: "abc123", User: "u1", Expires: "2026-12-16T10:15:00Z"}
}

func TestClaimCodeUnknownCode(t *testing.T) {
	store := &fakeStore{code: nil}
	result, err := ClaimCode(context.Background(), store, validClaimInput(), testNow())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.OK || result.Reason != ClaimReasonCode {
		t.Fatalf("result = %+v, want reason %q", result, ClaimReasonCode)
	}
	if store.createCalls != 0 {
		t.Error("CreateLink called for an unknown code")
	}
}

func TestClaimCodeExpiredCodeIsNotDeleted(t *testing.T) {
	store := &fakeStore{code: &LinkCode{ID: "c1", Code: "abc123", User: "u1", Expires: "2026-12-16T09:59:00Z"}}
	result, err := ClaimCode(context.Background(), store, validClaimInput(), testNow())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.OK || result.Reason != ClaimReasonCode {
		t.Fatalf("result = %+v, want reason %q", result, ClaimReasonCode)
	}
	if store.deletedCode != "" {
		t.Errorf("expired code was deleted (%q)", store.deletedCode)
	}
}

func TestClaimCodeBrokenExpiresIsRefused(t *testing.T) {
	store := &fakeStore{code: &LinkCode{ID: "c1", Code: "abc123", User: "u1", Expires: "завтра"}}
	result, err := ClaimCode(context.Background(), store, validClaimInput(), testNow())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.OK || result.Reason != ClaimReasonCode {
		t.Fatalf("result = %+v, want reason %q", result, ClaimReasonCode)
	}
}

func TestClaimCodeRefusesSecondAccount(t *testing.T) {
	store := &fakeStore{
		link: &Link{ID: "l1", User: "u2", TelegramID: "777"},
		code: validCode(),
	}
	result, err := ClaimCode(context.Background(), store, validClaimInput(), testNow())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.OK || result.Reason != ClaimReasonConflict {
		t.Fatalf("result = %+v, want reason %q", result, ClaimReasonConflict)
	}
	if store.createCalls != 0 {
		t.Error("CreateLink called for a conflicting Telegram id")
	}
}

func TestClaimCodeCreatesLinkWithDefaults(t *testing.T) {
	store := &fakeStore{code: validCode()}
	result, err := ClaimCode(context.Background(), store, validClaimInput(), testNow())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.OK || result.Link == nil {
		t.Fatalf("result = %+v, want a link", result)
	}
	if store.created.User != "u1" || store.created.TelegramID != "777" || store.created.TelegramUsername != "vasya" {
		t.Errorf("created link = %+v", store.created)
	}
	if store.created.Tz != "Europe/Moscow" || store.created.InactivityDays != 7 {
		t.Errorf("defaults not applied: %+v", store.created)
	}
	if store.created.LastInactivityPing != "" || store.created.CardMessageID != "" || store.created.CardDate != "" {
		t.Errorf("service fields must start empty: %+v", store.created)
	}
	if store.deletedCode != "c1" {
		t.Errorf("code %q was not deleted", store.deletedCode)
	}
}

func TestUnlinkWithoutLink(t *testing.T) {
	store := &fakeStore{}
	unlinked, err := Unlink(context.Background(), store, "777")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if unlinked {
		t.Error("reported an unlink that never happened")
	}
}

func TestUnlinkDeletesTheLink(t *testing.T) {
	store := &fakeStore{link: &Link{ID: "l1", User: "u1", TelegramID: "777"}}
	unlinked, err := Unlink(context.Background(), store, "777")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !unlinked || store.deletedLink != "l1" {
		t.Errorf("unlinked=%v deleted=%q", unlinked, store.deletedLink)
	}
}

func TestClaimCodePropagatesStoreErrors(t *testing.T) {
	boom := errors.New("pb down")
	store := &fakeStore{linkErr: boom}
	if _, err := ClaimCode(context.Background(), store, validClaimInput(), testNow()); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}
