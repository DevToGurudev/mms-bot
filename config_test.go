package main

import (
	"strings"
	"testing"
)

func getenvFrom(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

func validEnv() map[string]string {
	return map[string]string{
		"BOT_TOKEN":             "123:abc",
		"TELEGRAM_BOT_USERNAME": "@MMDSadhanabot",
		"TELEGRAM_API_ENV":      "prod",
		"PB_URL":                "http://127.0.0.1:8090/",
		"PB_SUPER_EMAIL":        "root@test.local",
		"PB_SUPER_PASS":         "secret",
		"DEFAULT_TZ":            "",
		"UNRELATED_VALUE":       "ignored",
	}
}

func TestLoadConfigReadsEveryKey(t *testing.T) {
	cfg, err := LoadConfig(getenvFrom(validEnv()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.BotToken != "123:abc" {
		t.Errorf("BotToken = %q", cfg.BotToken)
	}
	if cfg.PBURL != "http://127.0.0.1:8090" {
		t.Errorf("PBURL = %q, want the trailing slash trimmed", cfg.PBURL)
	}
	if cfg.SuperEmail != "root@test.local" || cfg.SuperPass != "secret" {
		t.Errorf("credentials = %q / %q", cfg.SuperEmail, cfg.SuperPass)
	}
	if cfg.DefaultTZ != "Europe/Moscow" {
		t.Errorf("DefaultTZ = %q, want Europe/Moscow", cfg.DefaultTZ)
	}
	if cfg.BotUsername != "mmdsadhanabot" {
		t.Errorf("BotUsername = %q, want the @ stripped and lowercased", cfg.BotUsername)
	}
	if cfg.TelegramAPIEnv != "prod" {
		t.Errorf("TelegramAPIEnv = %q, want prod", cfg.TelegramAPIEnv)
	}
}

func TestLoadConfigTelegramAPIEnv(t *testing.T) {
	env := validEnv()
	delete(env, "TELEGRAM_API_ENV")
	cfg, err := LoadConfig(getenvFrom(env))
	if err != nil {
		t.Fatalf("empty TELEGRAM_API_ENV must default to prod: %v", err)
	}
	if cfg.TelegramAPIEnv != "prod" {
		t.Errorf("default TelegramAPIEnv = %q, want prod", cfg.TelegramAPIEnv)
	}

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"test", "test"},
		{" Test ", "test"},
		{"prod", "prod"},
	} {
		env := validEnv()
		env["TELEGRAM_API_ENV"] = tc.raw
		cfg, err := LoadConfig(getenvFrom(env))
		if err != nil {
			t.Fatalf("TELEGRAM_API_ENV=%q: %v", tc.raw, err)
		}
		if cfg.TelegramAPIEnv != tc.want {
			t.Errorf("TELEGRAM_API_ENV=%q -> %q, want %q", tc.raw, cfg.TelegramAPIEnv, tc.want)
		}
	}

	env = validEnv()
	env["TELEGRAM_API_ENV"] = "staging"
	if _, err := LoadConfig(getenvFrom(env)); err == nil || !strings.Contains(err.Error(), "TELEGRAM_API_ENV") {
		t.Fatalf("err = %v, want TELEGRAM_API_ENV error", err)
	}
}

func TestLoadConfigKeepsExplicitZone(t *testing.T) {
	env := validEnv()
	env["DEFAULT_TZ"] = "Asia/Kolkata"
	cfg, err := LoadConfig(getenvFrom(env))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DefaultTZ != "Asia/Kolkata" {
		t.Errorf("DefaultTZ = %q", cfg.DefaultTZ)
	}
}

func TestLoadConfigRejectsUnknownZone(t *testing.T) {
	env := validEnv()
	env["DEFAULT_TZ"] = "Mars/Olympus"
	_, err := LoadConfig(getenvFrom(env))
	if err == nil || !strings.Contains(err.Error(), "DEFAULT_TZ") {
		t.Fatalf("err = %v, want DEFAULT_TZ error", err)
	}
}

func TestLoadConfigListsMissingKeys(t *testing.T) {
	env := validEnv()
	delete(env, "BOT_TOKEN")
	delete(env, "TELEGRAM_BOT_USERNAME")
	delete(env, "PB_SUPER_PASS")
	_, err := LoadConfig(getenvFrom(env))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, key := range []string{"BOT_TOKEN", "TELEGRAM_BOT_USERNAME", "PB_SUPER_PASS"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error %q does not name %s", err, key)
		}
	}
	if strings.Contains(err.Error(), "PB_SUPER_EMAIL") {
		t.Errorf("error %q names a key that is present", err)
	}
}

func TestVerifyBotUsername(t *testing.T) {
	if err := VerifyBotUsername("mmdsadhanabot", "MMDSadhanabot"); err != nil {
		t.Errorf("case must not matter: %v", err)
	}
	if err := VerifyBotUsername("@mmdsadhanabot", "@mmdsadhanabot"); err != nil {
		t.Errorf("leading @ must be accepted: %v", err)
	}
	err := VerifyBotUsername("mmdsadhanabot", "other_bot")
	if err == nil {
		t.Fatal("mismatch must fail")
	}
	for _, want := range []string{"mmdsadhanabot", "other_bot"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
	for _, pair := range [][2]string{{"", "any"}, {"expected", ""}, {"", ""}} {
		if VerifyBotUsername(pair[0], pair[1]) == nil {
			t.Errorf("VerifyBotUsername(%q, %q) must fail", pair[0], pair[1])
		}
	}
	if VerifyBotUsername("@MMDSadhanabot ", " mmdsadhanabot") != nil {
		t.Error("spaces and @ must be normalised on both sides")
	}
}
