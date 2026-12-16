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
		"BOT_TOKEN":       "123:abc",
		"PB_URL":          "http://127.0.0.1:8090/",
		"PB_SUPER_EMAIL":  "root@test.local",
		"PB_SUPER_PASS":   "secret",
		"DEFAULT_TZ":      "",
		"UNRELATED_VALUE": "ignored",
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
	delete(env, "PB_SUPER_PASS")
	_, err := LoadConfig(getenvFrom(env))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, key := range []string{"BOT_TOKEN", "PB_SUPER_PASS"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error %q does not name %s", err, key)
		}
	}
	if strings.Contains(err.Error(), "PB_SUPER_EMAIL") {
		t.Errorf("error %q names a key that is present", err)
	}
}
