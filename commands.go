package main

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Bot texts. The bot speaks Russian; there is no i18n layer because the
// audience is one sanga and Telegram has no per-user language setting we
// could rely on.
const (
	msgStartNoLink     = "Чтобы подключить аккаунт, откройте портал, страницу «Мой профиль» и нажмите «Подключить Telegram» — бот получит одноразовую ссылку."
	msgConflict        = "Этот Telegram уже привязан к другому аккаунту. Сначала отвяжите его командой /unlink под текущим аккаунтом."
	msgBadCode         = "Код недействителен или истёк. Получите новый на странице «Мой профиль» на портале."
	msgLinked          = "Готово: Telegram привязан к вашей учётной записи.\nЧасовой пояс: %s — /tz, если он не ваш.\nКарточка дня — /today."
	msgUnlinked        = "Telegram отвязан. Чтобы подключить снова, получите ссылку на портале, страница «Мой профиль»."
	msgNoLink          = "Этот Telegram ещё не привязан. Получите ссылку на портале, страница «Мой профиль»."
	msgNothingToUnlink = "Нечего отвязывать: этот Telegram не привязан."
	msgTzAsk           = "Часовой пояс: %s\nВыберите другой или отправьте /tz <зона>, например /tz Asia/Dubai."
	msgTzSaved         = "Часовой пояс: %s"
	msgTzInvalid       = "Неизвестный часовой пояс. Пример: /tz Asia/Dubai. Значение не изменено."
	msgPBUnavailable   = "PocketBase сейчас недоступен — ничего не сохранено. Повторите позже."
	msgUnknown         = "Не понял. /today — карточка дня, /settings — настройки."
)

// tzChoices are the buttons /tz offers; any other IANA zone can be typed.
var tzChoices = []string{"Europe/Moscow", "Asia/Kolkata", "UTC"}

// app carries what every handler needs. The Telegram client itself arrives as
// a handler argument, so tests never build a bot.
type app struct {
	cfg    Config
	client *Client
}

// telegramID is the string form stored in telegram_links.telegram_id.
func telegramID(user *models.User) string {
	if user == nil {
		return ""
	}
	return strconv.FormatInt(user.ID, 10)
}

// commandArgs returns the words after the command: `/start abc` -> ["abc"].
func commandArgs(msg *models.Message) []string {
	if msg == nil {
		return nil
	}
	fields := strings.Fields(msg.Text)
	if len(fields) < 2 {
		return nil
	}
	return fields[1:]
}

func (a *app) send(ctx context.Context, b *bot.Bot, chatID int64, text string, markup models.ReplyMarkup) {
	params := &bot.SendMessageParams{ChatID: chatID, Text: text}
	if markup != nil {
		params.ReplyMarkup = markup
	}
	if _, err := b.SendMessage(ctx, params); err != nil {
		log.Printf("send message to %d: %v", chatID, err)
	}
}

// linkOf returns the caller's link or nil, telling the person what to do when
// there is none.
func (a *app) linkOf(ctx context.Context, b *bot.Bot, chatID int64, user *models.User) *Link {
	link, err := a.client.FindLinkByTelegramID(ctx, telegramID(user))
	if err != nil {
		log.Printf("find link: %v", err)
		a.send(ctx, b, chatID, msgPBUnavailable, nil)
		return nil
	}
	if link == nil {
		a.send(ctx, b, chatID, msgNoLink, nil)
		return nil
	}
	return link
}

func (a *app) onStart(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	if msg == nil {
		return
	}
	chatID := msg.Chat.ID
	args := commandArgs(msg)

	link, err := a.client.FindLinkByTelegramID(ctx, telegramID(msg.From))
	if err != nil {
		log.Printf("find link: %v", err)
		a.send(ctx, b, chatID, msgPBUnavailable, nil)
		return
	}

	if link == nil && len(args) > 0 {
		result, err := ClaimCode(ctx, a.client, ClaimInput{
			Code:             args[0],
			TelegramID:       telegramID(msg.From),
			TelegramUsername: msg.From.Username,
			DefaultTZ:        a.cfg.DefaultTZ,
		}, time.Now())
		switch {
		case err != nil:
			log.Printf("claim code: %v", err)
			a.send(ctx, b, chatID, msgPBUnavailable, nil)
			return
		case result.Reason == ClaimReasonConflict:
			a.send(ctx, b, chatID, msgConflict, nil)
			return
		case result.Reason == ClaimReasonCode:
			a.send(ctx, b, chatID, msgBadCode, nil)
			return
		}
		link = result.Link
	}

	if link == nil {
		a.send(ctx, b, chatID, msgStartNoLink, nil)
		return
	}
	a.send(ctx, b, chatID, fmt.Sprintf(msgLinked, a.zoneName(link)), nil)
}

// zoneName is the zone shown to the person; a broken stored value falls back
// to the bot default instead of crashing the card.
func (a *app) zoneName(link *Link) string {
	if link != nil && link.Tz != "" {
		if zone, err := ParseZone(link.Tz); err == nil {
			return zone
		}
	}
	return a.cfg.DefaultTZ
}

func tzKeyboard(current string) *models.InlineKeyboardMarkup {
	row := make([]models.InlineKeyboardButton, 0, len(tzChoices))
	for _, zone := range tzChoices {
		label := zone
		if zone == current {
			label = "✓ " + zone
		}
		row = append(row, models.InlineKeyboardButton{Text: label, CallbackData: "tz:" + zone})
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{row}}
}

func (a *app) onTZ(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	if msg == nil {
		return
	}
	chatID := msg.Chat.ID
	link := a.linkOf(ctx, b, chatID, msg.From)
	if link == nil {
		return
	}
	current := a.zoneName(link)

	args := commandArgs(msg)
	if len(args) == 0 {
		a.send(ctx, b, chatID, fmt.Sprintf(msgTzAsk, current), tzKeyboard(current))
		return
	}

	zone, err := ParseZone(args[0])
	if err != nil {
		a.send(ctx, b, chatID, msgTzInvalid, nil)
		return
	}
	if err := a.client.UpdateLink(ctx, link.ID, map[string]any{"tz": zone}); err != nil {
		log.Printf("update tz: %v", err)
		a.send(ctx, b, chatID, msgPBUnavailable, nil)
		return
	}
	a.send(ctx, b, chatID, fmt.Sprintf(msgTzSaved, zone), nil)
}

func (a *app) onTZCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	query := update.CallbackQuery
	if query == nil {
		return
	}
	// Every callback is answered, even a refused one: Telegram keeps retrying
	// an unanswered callback button.
	answer := &bot.AnswerCallbackQueryParams{CallbackQueryID: query.ID}
	defer func() {
		if _, err := b.AnswerCallbackQuery(ctx, answer); err != nil {
			log.Printf("answer callback: %v", err)
		}
	}()

	zone, err := ParseZone(strings.TrimPrefix(query.Data, "tz:"))
	if err != nil {
		answer.Text = msgTzInvalid
		return
	}
	link, err := a.client.FindLinkByTelegramID(ctx, telegramID(&query.From))
	if err != nil || link == nil {
		log.Printf("find link for callback: %v", err)
		answer.Text = msgNoLink
		return
	}
	if err := a.client.UpdateLink(ctx, link.ID, map[string]any{"tz": zone}); err != nil {
		log.Printf("update tz: %v", err)
		answer.Text = msgPBUnavailable
		return
	}
	answer.Text = fmt.Sprintf(msgTzSaved, zone)

	if query.Message.Message != nil {
		chatID := query.Message.Message.Chat.ID
		if _, err := b.EditMessageText(ctx, &bot.EditMessageTextParams{
			ChatID:      chatID,
			MessageID:   query.Message.Message.ID,
			Text:        fmt.Sprintf(msgTzAsk, zone),
			ReplyMarkup: tzKeyboard(zone),
		}); err != nil {
			log.Printf("edit tz message: %v", err)
		}
	}
}

func (a *app) onUnlink(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	if msg == nil {
		return
	}
	chatID := msg.Chat.ID
	unlinked, err := Unlink(ctx, a.client, telegramID(msg.From))
	if err != nil {
		log.Printf("unlink: %v", err)
		a.send(ctx, b, chatID, msgPBUnavailable, nil)
		return
	}
	if !unlinked {
		a.send(ctx, b, chatID, msgNothingToUnlink, nil)
		return
	}
	a.send(ctx, b, chatID, msgUnlinked, nil)
}

// onDefault is the last handler: text that matched no command and no pending
// field. The bot never guesses which metric was meant.
func (a *app) onDefault(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update.Message == nil {
		return
	}
	a.send(ctx, b, update.Message.Chat.ID, msgUnknown, nil)
}

// register wires every handler. Commands use MatchTypeCommandStartOnly so a
// word that merely contains "/start" does not trigger them.
func register(b *bot.Bot, a *app) {
	b.RegisterHandler(bot.HandlerTypeMessageText, "start", bot.MatchTypeCommandStartOnly, a.onStart)
	b.RegisterHandler(bot.HandlerTypeMessageText, "tz", bot.MatchTypeCommandStartOnly, a.onTZ)
	b.RegisterHandler(bot.HandlerTypeMessageText, "unlink", bot.MatchTypeCommandStartOnly, a.onUnlink)
}
