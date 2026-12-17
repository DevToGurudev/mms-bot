package main

import (
	"testing"
	"time"
)

func at(day, hour int) time.Time {
	return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC)
}

func TestPendingTakeReturnsTheValue(t *testing.T) {
	store := NewPendingStore()
	store.Set(1, Pending{Metric: "japa_rounds", Date: "2026-12-16", Expires: at(16, 10)})

	pending, ok := store.Take(1, at(16, 9))
	if !ok || pending.Metric != "japa_rounds" || pending.Date != "2026-12-16" {
		t.Fatalf("pending = %+v ok=%v", pending, ok)
	}
	if _, ok := store.Take(1, at(16, 9)); ok {
		t.Error("the second Take returned the same pending field")
	}
}

func TestPendingExpires(t *testing.T) {
	store := NewPendingStore()
	store.Set(1, Pending{Metric: "japa_rounds", Date: "2026-12-16", Expires: at(16, 10)})

	if _, ok := store.Take(1, at(16, 11)); ok {
		t.Fatal("expired pending field was returned")
	}
	if _, ok := store.Take(1, at(16, 9)); ok {
		t.Error("expired entry was not removed")
	}
}

func TestPendingIsPerChat(t *testing.T) {
	store := NewPendingStore()
	store.Set(1, Pending{Metric: "japa_rounds", Date: "2026-12-16", Expires: at(16, 10)})

	if _, ok := store.Take(2, at(16, 9)); ok {
		t.Error("chat 2 saw chat 1's pending field")
	}
	if _, ok := store.Take(1, at(16, 9)); !ok {
		t.Error("chat 1 lost its own pending field")
	}
}

func TestPendingClear(t *testing.T) {
	store := NewPendingStore()
	store.Set(1, Pending{Metric: "japa_rounds", Date: "2026-12-16", Expires: at(16, 10)})
	store.Clear(1)
	if _, ok := store.Take(1, at(16, 9)); ok {
		t.Error("Clear left the pending field")
	}
}

func TestPlanTextWithoutPendingField(t *testing.T) {
	plan := PlanText(nil, "16")
	if plan.Kind != PlanPick {
		t.Fatalf("kind = %q, want %q", plan.Kind, PlanPick)
	}
}

func TestPlanTextRejectsBadValue(t *testing.T) {
	pending := &Pending{Metric: "wake_up_time", Date: "2026-12-16"}
	plan := PlanText(pending, "630")
	if plan.Kind != PlanInvalid {
		t.Fatalf("kind = %q, want %q", plan.Kind, PlanInvalid)
	}
	if plan.Error == "" {
		t.Error("no error text")
	}
	if pending.Metric != "wake_up_time" {
		t.Error("PlanText must not consume the pending field")
	}
}

func TestPlanTextKeepsTheCardDate(t *testing.T) {
	pending := &Pending{Metric: "japa_rounds", Date: "2026-12-15"}
	plan := PlanText(pending, "16")
	if plan.Kind != PlanValue {
		t.Fatalf("kind = %q, want %q", plan.Kind, PlanValue)
	}
	if plan.Metric != "japa_rounds" || plan.Date != "2026-12-15" || plan.Value != "16" {
		t.Errorf("plan = %+v", plan)
	}
}

func TestPlanTextNormalisesTheValue(t *testing.T) {
	pending := &Pending{Metric: "wake_up_time", Date: "2026-12-16"}
	plan := PlanText(pending, " 6:30 ")
	if plan.Value != "06:30" {
		t.Errorf("value = %q, want 06:30", plan.Value)
	}
}
