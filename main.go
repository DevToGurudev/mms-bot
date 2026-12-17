package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // zones must work on a bare server without /usr/share/zoneinfo

	"github.com/go-telegram/bot"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)

	cfg, err := LoadConfig(os.Getenv)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	application := &app{cfg: cfg, client: NewClient(cfg, nil)}

	telegram, err := bot.New(cfg.BotToken,
		// Text that matched no command goes to the pending-field handler; in
		// this build it answers with a hint instead of guessing a metric.
		bot.WithDefaultHandler(application.onDefault),
		// Callback prefixes are registered up front; each handler answers its
		// own query (Telegram retries unanswered callbacks).
		bot.WithCallbackQueryDataHandler("tz:", bot.MatchTypePrefix, application.onTZCallback),
	)
	if err != nil {
		log.Fatalf("telegram: %v", err)
	}
	register(telegram, application)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Printf("mms-bot started, tz default %s", cfg.DefaultTZ)
	telegram.Start(ctx)
	log.Printf("mms-bot stopped")
}
