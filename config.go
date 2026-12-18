package main

import (
	"fmt"
	"strings"
)

// Config is everything the bot needs from the environment. Secrets live in
// `.env` (systemd EnvironmentFile on the server) and never in git. The same
// binary serves both environments: the test bot reads repos/mms-bot/.env and
// the prod bot reads /opt/mms-bot/.env, each with its own BOT_TOKEN.
type Config struct {
	BotToken    string
	BotUsername string
	PBURL       string
	SuperEmail  string
	SuperPass   string
	DefaultTZ   string
}

// LoadConfig reads the six keys through the given getenv so tests do not need
// a real environment. An empty DEFAULT_TZ falls back to Europe/Moscow; an
// unknown zone is a configuration error, not a silent UTC.
func LoadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		BotToken:    strings.TrimSpace(getenv("BOT_TOKEN")),
		BotUsername: normalizeUsername(getenv("TELEGRAM_BOT_USERNAME")),
		PBURL:       strings.TrimRight(strings.TrimSpace(getenv("PB_URL")), "/"),
		SuperEmail:  strings.TrimSpace(getenv("PB_SUPER_EMAIL")),
		SuperPass:   strings.TrimSpace(getenv("PB_SUPER_PASS")),
		DefaultTZ:   strings.TrimSpace(getenv("DEFAULT_TZ")),
	}
	if cfg.DefaultTZ == "" {
		cfg.DefaultTZ = "Europe/Moscow"
	}

	var missing []string
	for _, key := range []struct {
		name  string
		value string
	}{
		{"BOT_TOKEN", cfg.BotToken},
		{"TELEGRAM_BOT_USERNAME", cfg.BotUsername},
		{"PB_URL", cfg.PBURL},
		{"PB_SUPER_EMAIL", cfg.SuperEmail},
		{"PB_SUPER_PASS", cfg.SuperPass},
	} {
		if key.value == "" {
			missing = append(missing, key.name)
		}
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing environment: %s", strings.Join(missing, ", "))
	}

	zone, err := ParseZone(cfg.DefaultTZ)
	if err != nil {
		return Config{}, fmt.Errorf("DEFAULT_TZ: %w", err)
	}
	cfg.DefaultTZ = zone
	return cfg, nil
}

// normalizeUsername accepts "@Name" or " name " the same way.
func normalizeUsername(name string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "@")))
}

// VerifyBotUsername guards against a token put into the wrong environment:
// Telegram username matching is case-insensitive and a leading "@" is optional,
// but the name itself must be exactly the one this environment expects.
func VerifyBotUsername(expected, actual string) error {
	want := normalizeUsername(expected)
	got := normalizeUsername(actual)
	if want == "" {
		return fmt.Errorf("expected bot username is empty")
	}
	if got == "" {
		return fmt.Errorf("telegram returned an empty bot username for token expecting @%s", want)
	}
	if want != got {
		return fmt.Errorf("bot token belongs to @%s, expected @%s", got, want)
	}
	return nil
}
