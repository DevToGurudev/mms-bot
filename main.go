package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // zones must work on a bare server without /usr/share/zoneinfo

	"github.com/go-telegram/bot"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)

	cfg, err := LoadConfig(os.Getenv)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	application := &app{cfg: cfg, client: NewClient(cfg, nil), pending: NewPendingStore()}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	botOptions := []bot.Option{
		// Text that matched no command goes to the pending-field handler.
		bot.WithDefaultHandler(application.onDefault),
		// One update at a time: read-merge-write and pending must not race.
		bot.WithNotAsyncHandlers(),
		// Callback prefixes are registered up front; each handler answers its
		// own query (Telegram retries unanswered callbacks).
		bot.WithCallbackQueryDataHandler("tz:", bot.MatchTypePrefix, application.onTZCallback),
		bot.WithCallbackQueryDataHandler("f:", bot.MatchTypePrefix, application.onField),
		bot.WithCallbackQueryDataHandler("x:", bot.MatchTypePrefix, application.onCancel),
	}
	if cfg.TelegramAPIEnv == "test" {
		// The whole process talks to the Telegram Test Server: getMe, polling
		// and every reply go to https://api.telegram.org/bot<token>/test/...
		botOptions = append(botOptions, bot.UseTestEnvironment())
	}
	telegram, err := bot.New(cfg.BotToken, botOptions...)
	if err != nil {
		log.Fatalf("telegram: %v", err)
	}
	// Identify the bot before polling: a token from the other environment (or
	// an invalid one) must stop the process instead of silently stealing or
	// ignoring updates. Errors from this client scrub the token from URLs.
	meCtx, cancelMe := context.WithTimeout(ctx, 15*time.Second)
	me, err := telegram.GetMe(meCtx)
	cancelMe()
	if err != nil {
		log.Fatalf("telegram getMe: %v", err)
	}
	if err := VerifyBotUsername(cfg.BotUsername, me.Username); err != nil {
		log.Fatalf("bot identity: %v", err)
	}
	register(telegram, application)

	// One check on startup and then hourly: the reminder has no clock of its
	// own and compares dates, so hourly polling is all the precision it needs.
	go func() {
		runInactivityCheck := func() {
			checkCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			err := CheckInactivity(checkCtx, application.client, time.Now(), func(ctx context.Context, chatID int64, text string) error {
				_, sendErr := telegram.SendMessage(ctx, &bot.SendMessageParams{ChatID: chatID, Text: text})
				return sendErr
			})
			if err != nil {
				log.Printf("inactivity check: %v", err)
			}
		}
		runInactivityCheck()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runInactivityCheck()
			}
		}
	}()

	log.Printf("mms-bot started as @%s, tz default %s", me.Username, cfg.DefaultTZ)
	telegram.Start(ctx)
	log.Printf("mms-bot stopped")
}
