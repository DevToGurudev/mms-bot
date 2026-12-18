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
