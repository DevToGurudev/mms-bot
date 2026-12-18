package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"
)

// linkStore is the slice of Client that linking needs. ClaimCode is the one
// place where a wrong link would silently attach somebody's sadhana to the
// wrong person, so it is tested against a fake instead of a fake server.
type linkStore interface {
	FindLinkByTelegramID(ctx context.Context, telegramID string) (*Link, error)
	FindCode(ctx context.Context, code string) (*LinkCode, error)
	CreateLink(ctx context.Context, link Link) (*Link, error)
	DeleteLink(ctx context.Context, id string) error
	DeleteCode(ctx context.Context, id string) error
}

var _ linkStore = (*Client)(nil)

// ClaimInput is one `/start <code>` from Telegram.
type ClaimInput struct {
	Code             string
	TelegramID       string
	TelegramUsername string
	// DefaultTZ comes from Config.DefaultTZ; the zone is a per-person setting,
	// not something Telegram tells us.
	DefaultTZ string
}

// Claim result reasons. Anything but OK is shown to the person verbatim.
const (
	ClaimReasonCode          = "code"
	ClaimReasonConflict      = "conflict"
	ClaimReasonAccountLinked = "account_linked"
)

// ClaimResult is either a fresh link or the reason the code was refused.
type ClaimResult struct {
	OK     bool
	Reason string
	Link   *Link
}

var codeFormat = regexp.MustCompile(`^[A-Za-z0-9]{12}$`)

func validCodeFormat(code string) bool {
	return codeFormat.MatchString(code)
}

// ClaimCode redeems a one-time portal code. A Telegram id can belong to one
// account only: when it is already linked, the bot refuses and asks for
// /unlink under the current account instead of re-pointing the link.
func ClaimCode(ctx context.Context, store linkStore, in ClaimInput, now time.Time) (ClaimResult, error) {
	if !validCodeFormat(in.Code) {
		return ClaimResult{Reason: ClaimReasonCode}, nil
	}

	existing, err := store.FindLinkByTelegramID(ctx, in.TelegramID)
	if err != nil {
		return ClaimResult{}, err
	}

	code, err := store.FindCode(ctx, in.Code)
	if err != nil {
		return ClaimResult{}, err
	}
	if code == nil {
		return ClaimResult{Reason: ClaimReasonCode}, nil
	}
	expires, err := time.Parse(time.RFC3339, code.Expires)
	if err != nil || !now.Before(expires) {
		// Leave the record alone: an expired code simply stops working.
		return ClaimResult{Reason: ClaimReasonCode}, nil
	}

	if existing != nil {
		if code.User != existing.User {
			return ClaimResult{Reason: ClaimReasonConflict}, nil
		}
		if err := store.DeleteCode(ctx, code.ID); err != nil {
			return ClaimResult{}, err
		}
		return ClaimResult{OK: true, Link: existing}, nil
	}

	created, err := store.CreateLink(ctx, Link{
		User:             code.User,
		TelegramID:       in.TelegramID,
		TelegramUsername: in.TelegramUsername,
		Tz:               in.DefaultTZ,
		InactivityDays:   7,
	})
	if err != nil {
		if errors.Is(err, errAccountLinked) {
			return ClaimResult{Reason: ClaimReasonAccountLinked}, nil
		}
		return ClaimResult{}, fmt.Errorf("create link: %w", err)
	}
	if err := store.DeleteCode(ctx, code.ID); err != nil {
		// The link exists; a leftover code is harmless (it expires), so the
		// person is told they are connected.
		return ClaimResult{OK: true, Link: created}, nil
	}
	return ClaimResult{OK: true, Link: created}, nil
}

// Unlink drops the link of this Telegram id. It reports false when there was
// nothing to unlink, so the bot can say so instead of pretending.
func Unlink(ctx context.Context, store linkStore, telegramID string) (bool, error) {
	link, err := store.FindLinkByTelegramID(ctx, telegramID)
	if err != nil {
		return false, err
	}
	if link == nil {
		return false, nil
	}
	if err := store.DeleteLink(ctx, link.ID); err != nil {
		return false, err
	}
	return true, nil
}
