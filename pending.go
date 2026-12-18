package main

import (
	"fmt"
	"sync"
	"time"
)

// PendingTTL is how long the bot waits for the value of a tapped field. Long
// enough to finish a japa round and type it, short enough that a stale tap
// does not capture the next unrelated message.
const PendingTTL = 10 * time.Minute

// Pending is the field a person tapped, and the day it belongs to. The date
// is remembered with the field: a card for yesterday must keep writing to
// yesterday.
type Pending struct {
	Metric  string
	Date    string
	Expires time.Time
	// QuestionMessageID is the bot's "send the value" message with the cancel
	// button, so the next field tap can retire it.
	QuestionMessageID int
}

// PendingStore keeps one pending field per chat. It is in memory on purpose:
// losing it means the person taps the button again, and a restart must not
// resurrect a question that is no longer on screen.
type PendingStore struct {
	mu    sync.Mutex
	items map[int64]Pending
}

func NewPendingStore() *PendingStore {
	return &PendingStore{items: map[int64]Pending{}}
}

func (s *PendingStore) Set(chatID int64, pending Pending) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[chatID] = pending
}

// Take returns and removes the pending field; an expired entry is dropped
// and reported as absent.
func (s *PendingStore) Take(chatID int64, now time.Time) (Pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, ok := s.items[chatID]
	if !ok {
		return Pending{}, false
	}
	delete(s.items, chatID)
	if !now.Before(pending.Expires) {
		return Pending{}, false
	}
	return pending, true
}

func (s *PendingStore) Clear(chatID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items, chatID)
}

// ClearIf drops the pending field only when it is the one named by an old
// question's cancel button; a newer field stays pending.
func (s *PendingStore) ClearIf(chatID int64, metric, date string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if pending, ok := s.items[chatID]; ok && pending.Metric == metric && pending.Date == date {
		delete(s.items, chatID)
	}
}

// Plan kinds: what the bot should do with a text message.
const (
	PlanPick    = "pick"    // no field tapped: ask for the card, never guess
	PlanInvalid = "invalid" // the field is known, the value is not
	PlanValue   = "value"   // save it
)

// Plan is the decision for one text message.
type Plan struct {
	Kind   string
	Metric string
	Date   string
	Value  string
	Error  string
}

// PlanText turns a typed message into a save, a retry or a hint. It never
// picks a metric on its own.
func PlanText(pending *Pending, raw string) Plan {
	if pending == nil {
		return Plan{Kind: PlanPick}
	}
	value, err := ParseValue(pending.Metric, raw)
	if err != nil {
		return Plan{
			Kind:   PlanInvalid,
			Metric: pending.Metric,
			Date:   pending.Date,
			Error:  fmt.Sprintf("%s: %v", Labels[pending.Metric], err),
		}
	}
	return Plan{Kind: PlanValue, Metric: pending.Metric, Date: pending.Date, Value: value}
}
