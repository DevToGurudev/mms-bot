package main

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"
)

// PingInput is everything ShouldPing needs: the reference date the reminder
// counts from (last filled day, or the linking day when nothing was filled
// yet), the last ping and today's date in the participant's zone.
type PingInput struct {
	LastFilledDate string
	LinkedDate     string
	LastPingDate   string
	Today          string
	Days           int
}

// ShouldPing decides whether the "long time no entry" reminder is due. It has
// no clock of its own — the caller passes Today — and compares whole UTC
// calendar days, so it is pure and testable.
func ShouldPing(in PingInput) bool {
	if in.Days <= 0 {
		return false
	}
	reference := in.LastFilledDate
	if reference == "" {
		reference = in.LinkedDate
	}
	if reference == "" {
		return false
	}
	today, err := ParseISODate(in.Today)
	if err != nil {
		return false
	}
	referenceDay, err := ParseISODate(reference)
	if err != nil {
		return false
	}
	if int(today.Sub(referenceDay).Hours()/24) < in.Days {
		return false
	}
	if in.LastPingDate != "" {
		lastPing, err := ParseISODate(in.LastPingDate)
		if err != nil {
			return false
		}
		if int(today.Sub(lastPing).Hours()/24) < in.Days {
			return false
		}
	}
	return true
}

// ParseInactivityDays reads the `/inactivity <N>` argument: 0 disables the
// reminder, 1..365 sets the gap in days.
func ParseInactivityDays(raw string) (int, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return 0, false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	days, err := strconv.Atoi(value)
	if err != nil || days < 0 || days > 365 {
		return 0, false
	}
	return days, true
}

// linkedDate turns the stored link timestamp into a civil date in the
// participant's zone; slicing the UTC timestamp could be a day off near
// midnight.
func linkedDate(created string, loc *time.Location) string {
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05.000Z", "2006-01-02 15:04:05Z"} {
		if parsed, err := time.Parse(layout, created); err == nil {
			return LocalDate(parsed, loc)
		}
	}
	if len(created) > 10 {
		return created[:10]
	}
	return created
}

// CheckInactivity walks every link and reminds those who have not filled
// anything for inactivity_days days. A failed link is logged and skipped:
// one person's broken row must not stop the others' reminders.
func CheckInactivity(ctx context.Context, c *Client, now time.Time, send func(ctx context.Context, chatID int64, text string) error) error {
	links, err := c.ListLinks(ctx)
	if err != nil {
		return err
	}
	for i := range links {
		link := &links[i]
		today := LocalDate(now, ZoneOf(link.Tz, c.cfg.DefaultTZ))
		lastFilled, err := c.LastFilledDate(ctx, link.User)
		if err != nil {
			log.Printf("inactivity: last filled for %s: %v", link.ID, err)
			continue
		}
		if !ShouldPing(PingInput{
			LastFilledDate: lastFilled,
			LinkedDate:     linkedDate(link.Created, ZoneOf(link.Tz, c.cfg.DefaultTZ)),
			LastPingDate:   link.LastInactivityPing,
			Today:          today,
			Days:           link.InactivityDays,
		}) {
			continue
		}
		chatID, err := strconv.ParseInt(link.TelegramID, 10, 64)
		if err != nil {
			log.Printf("inactivity: bad telegram id %q", link.TelegramID)
			continue
		}
		if err := send(ctx, chatID, msgInactivity); err != nil {
			// Still record the attempt: a blocked bot would otherwise be
			// retried and logged every hour forever.
			log.Printf("inactivity: send to %d: %v", chatID, err)
		}
		if err := c.UpdateLink(ctx, link.ID, map[string]any{"last_inactivity_ping": today}); err != nil {
			log.Printf("inactivity: record ping %s: %v", link.ID, err)
		}
	}
	return nil
}
