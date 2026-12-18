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
	msgStartNoLink        = "Чтобы подключить аккаунт, откройте портал, страницу «Мой профиль» и нажмите «Подключить Telegram» — бот получит одноразовую ссылку."
	msgConflict           = "Этот Telegram уже привязан к другому аккаунту. Сначала отвяжите его командой /unlink под текущим аккаунтом."
	msgAccountLinked      = "Этот аккаунт уже привязан к другому Telegram. Отвяжите его на портале или командой /unlink в старом Telegram, затем получите новый код."
	msgPrivateOnly        = "Бот работает только в личных сообщениях."
	msgBadCode            = "Код недействителен или истёк. Получите новый на странице «Мой профиль» на портале."
	msgTzFooter           = "Часовой пояс: %s — /tz, если он не ваш."
	msgUnlinked           = "Telegram отвязан. Чтобы подключить снова, получите ссылку на портале, страница «Мой профиль»."
	msgNoLink             = "Этот Telegram ещё не привязан. Получите ссылку на портале, страница «Мой профиль»."
	msgNothingToUnlink    = "Нечего отвязывать: этот Telegram не привязан."
	msgTzAsk              = "Часовой пояс: %s\nВыберите другой или отправьте /tz <зона>, например /tz Asia/Dubai."
	msgTzSaved            = "Часовой пояс: %s"
	msgTzInvalid          = "Неизвестный часовой пояс. Пример: /tz Asia/Dubai. Значение не изменено."
	msgPBUnavailable      = "PocketBase сейчас недоступен — ничего не сохранено. Повторите позже."
	msgPickField          = "Выберите поле на карточке — /today."
	msgCancelled          = "Отменено."
	msgAskValue           = "%s: отправьте значение."
	msgSavedValue         = "✅ %s %s"
	msgStaleButton        = "Кнопка устарела — откройте /today."
	msgInactivity         = "Давно не заполняли садхану. Карточка дня — /today."
	msgSettings           = "Настройки:\nЧасовой пояс: %s — /tz\nНапоминание: %s — /inactivity <число>\nОтвязка: /unlink"
	msgInactivityDays     = "%d дн. без записи"
	msgInactivityOff      = "выключено"
	msgInactivitySaved    = "Напоминание: %d дн. без записи."
	msgInactivityUsag     = "Укажите число дней от 0 до 365: /inactivity 7. 0 — выключить."
	msgInactivityDisabled = "Напоминание выключено."
)

// tzChoices are the buttons /tz offers; any other IANA zone can be typed.
var tzChoices = []string{"Europe/Moscow", "Asia/Kolkata", "UTC"}

// app carries what every handler needs. The Telegram client itself arrives as
// a handler argument, so tests never build a bot.
type app struct {
	cfg     Config
	client  *Client
	pending *PendingStore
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

func isPrivateMessage(msg *models.Message) bool {
	return msg != nil && msg.From != nil && msg.Chat.Type == models.ChatTypePrivate
}

func isPrivateCallback(q *models.CallbackQuery) bool {
	return q != nil && q.Message.Message != nil && q.Message.Message.Chat.Type == models.ChatTypePrivate
}

func isNotModified(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "message is not modified")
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
	if !isPrivateMessage(msg) {
		a.send(ctx, b, chatID, msgPrivateOnly, nil)
		return
	}
	args := commandArgs(msg)

	link, err := a.client.FindLinkByTelegramID(ctx, telegramID(msg.From))
	if err != nil {
		log.Printf("find link: %v", err)
		a.send(ctx, b, chatID, msgPBUnavailable, nil)
		return
	}

	if len(args) > 0 {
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
		case result.Reason == ClaimReasonAccountLinked:
			a.send(ctx, b, chatID, msgAccountLinked, nil)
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
	// The first card doubles as the "connected" confirmation: it carries the
	// timezone line, because the bot cannot know the person's zone.
	today := LocalDate(time.Now(), ZoneOf(link.Tz, a.cfg.DefaultTZ))
	a.showCard(ctx, b, chatID, link, today, fmt.Sprintf(msgTzFooter, a.zoneName(link)))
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
	if !isPrivateMessage(msg) {
		a.send(ctx, b, msg.Chat.ID, msgPrivateOnly, nil)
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
	if !isPrivateCallback(query) {
		return
	}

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
		}); err != nil && !isNotModified(err) {
			log.Printf("edit tz message: %v", err)
		}
	}
}

func (a *app) onSettings(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	if msg == nil {
		return
	}
	if !isPrivateMessage(msg) {
		a.send(ctx, b, msg.Chat.ID, msgPrivateOnly, nil)
		return
	}
	chatID := msg.Chat.ID
	link := a.linkOf(ctx, b, chatID, msg.From)
	if link == nil {
		return
	}
	days := msgInactivityOff
	if link.InactivityDays > 0 {
		days = fmt.Sprintf(msgInactivityDays, link.InactivityDays)
	}
	a.send(ctx, b, chatID, fmt.Sprintf(msgSettings, a.zoneName(link), days), nil)
}

func (a *app) onInactivity(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	if msg == nil {
		return
	}
	if !isPrivateMessage(msg) {
		a.send(ctx, b, msg.Chat.ID, msgPrivateOnly, nil)
		return
	}
	chatID := msg.Chat.ID
	link := a.linkOf(ctx, b, chatID, msg.From)
	if link == nil {
		return
	}
	args := commandArgs(msg)
	if len(args) == 0 {
		a.send(ctx, b, chatID, msgInactivityUsag, nil)
		return
	}
	days, ok := ParseInactivityDays(args[0])
	if !ok {
		a.send(ctx, b, chatID, msgInactivityUsag, nil)
		return
	}
	if err := a.client.UpdateLink(ctx, link.ID, map[string]any{"inactivity_days": days}); err != nil {
		log.Printf("update inactivity_days: %v", err)
		a.send(ctx, b, chatID, msgPBUnavailable, nil)
		return
	}
	if days == 0 {
		a.send(ctx, b, chatID, msgInactivityDisabled, nil)
		return
	}
	a.send(ctx, b, chatID, fmt.Sprintf(msgInactivitySaved, days), nil)
}

func (a *app) onUnlink(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	if msg == nil {
		return
	}
	if !isPrivateMessage(msg) {
		a.send(ctx, b, msg.Chat.ID, msgPrivateOnly, nil)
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

// showCard renders the day into its card message: edits the current card when
// it already shows this date, otherwise sends a new one and remembers its id.
// The remembered id+date in telegram_links is what lets the card be updated
// in place after every saved field.
func (a *app) showCard(ctx context.Context, b *bot.Bot, chatID int64, link *Link, dateISO, footer string) {
	values, err := a.client.ReadDay(ctx, link.User, dateISO)
	if err != nil {
		log.Printf("read day %s: %v", dateISO, err)
		a.send(ctx, b, chatID, msgPBUnavailable, nil)
		return
	}
	day, err := ParseISODate(dateISO)
	if err != nil {
		log.Printf("bad card date %q: %v", dateISO, err)
		a.send(ctx, b, chatID, msgPBUnavailable, nil)
		return
	}
	text := RenderCard(day, values)
	if footer != "" {
		text += "\n\n" + footer
	}
	markup := CardKeyboard(dateISO)

	if link.CardMessageID != "" && link.CardDate == dateISO {
		if messageID, convErr := strconv.Atoi(link.CardMessageID); convErr == nil {
			if _, editErr := b.EditMessageText(ctx, &bot.EditMessageTextParams{
				ChatID:      chatID,
				MessageID:   messageID,
				Text:        text,
				ReplyMarkup: markup,
			}); editErr == nil || isNotModified(editErr) {
				return
			} else {
				log.Printf("edit card %d: %v", messageID, editErr)
			}
		}
	}

	sent, err := b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      chatID,
		Text:        text,
		ReplyMarkup: markup,
	})
	if err != nil {
		log.Printf("send card: %v", err)
		return
	}
	link.CardMessageID = strconv.Itoa(sent.ID)
	link.CardDate = dateISO
	if err := a.client.UpdateLink(ctx, link.ID, map[string]any{
		"card_message_id": link.CardMessageID,
		"card_date":       link.CardDate,
	}); err != nil {
		log.Printf("save card id: %v", err)
	}
}

// refreshCard edits the card in place after a field was saved, when the card
// on screen is the day that was just written.
func (a *app) refreshCard(ctx context.Context, b *bot.Bot, chatID int64, link *Link, dateISO string) {
	if link.CardMessageID == "" || link.CardDate != dateISO {
		return
	}
	values, err := a.client.ReadDay(ctx, link.User, dateISO)
	if err != nil {
		log.Printf("refresh card: %v", err)
		return
	}
	day, err := ParseISODate(dateISO)
	if err != nil {
		return
	}
	messageID, err := strconv.Atoi(link.CardMessageID)
	if err != nil {
		return
	}
	text := RenderCard(day, values) + "\n\n" + fmt.Sprintf(msgTzFooter, a.zoneName(link))
	if _, err := b.EditMessageText(ctx, &bot.EditMessageTextParams{
		ChatID:      chatID,
		MessageID:   messageID,
		Text:        text,
		ReplyMarkup: CardKeyboard(dateISO),
	}); err != nil && !isNotModified(err) {
		log.Printf("refresh card %d: %v", messageID, err)
	}
}

func (a *app) onToday(ctx context.Context, b *bot.Bot, update *models.Update) {
	a.cardForDay(ctx, b, update, 0)
}

func (a *app) onYesterday(ctx context.Context, b *bot.Bot, update *models.Update) {
	a.cardForDay(ctx, b, update, -1)
}

// cardForDay shows today (shift 0) or yesterday (shift -1) in the person's
// own zone. Yesterday is computed as a calendar shift, never by subtracting
// a number of hours, so DST transitions cannot move the date.
func (a *app) cardForDay(ctx context.Context, b *bot.Bot, update *models.Update, shift int) {
	msg := update.Message
	if msg == nil {
		return
	}
	if !isPrivateMessage(msg) {
		a.send(ctx, b, msg.Chat.ID, msgPrivateOnly, nil)
		return
	}
	chatID := msg.Chat.ID
	// Opening today's/yesterday's card resets any pending field from an older
	// card: the next text must never land on a date the person moved away from.
	a.pending.Clear(chatID)
	link := a.linkOf(ctx, b, chatID, msg.From)
	if link == nil {
		return
	}
	today := LocalDate(time.Now(), ZoneOf(link.Tz, a.cfg.DefaultTZ))
	dateISO := today
	if shift != 0 {
		shifted, err := ShiftDays(today, shift)
		if err != nil {
			log.Printf("shift date: %v", err)
			a.send(ctx, b, chatID, msgPBUnavailable, nil)
			return
		}
		dateISO = shifted
	}
	a.showCard(ctx, b, chatID, link, dateISO, fmt.Sprintf(msgTzFooter, a.zoneName(link)))
}

// onField handles a field button from the day card: it remembers the field
// and the date, then asks for the value.
func (a *app) onField(ctx context.Context, b *bot.Bot, update *models.Update) {
	query := update.CallbackQuery
	if query == nil {
		return
	}
	answer := &bot.AnswerCallbackQueryParams{CallbackQueryID: query.ID}
	defer func() {
		if _, err := b.AnswerCallbackQuery(ctx, answer); err != nil {
			log.Printf("answer callback: %v", err)
		}
	}()
	if !isPrivateCallback(query) {
		return
	}

	parts := strings.SplitN(query.Data, ":", 3)
	if len(parts) != 3 {
		answer.Text = msgStaleButton
		return
	}
	metric, dateISO := parts[1], parts[2]
	if !isMetric(metric) {
		answer.Text = msgStaleButton
		return
	}
	if _, err := ParseISODate(dateISO); err != nil {
		answer.Text = msgStaleButton
		return
	}
	link, err := a.client.FindLinkByTelegramID(ctx, telegramID(&query.From))
	if err != nil {
		log.Printf("find link for callback: %v", err)
		answer.Text = msgPBUnavailable
		return
	}
	if link == nil {
		answer.Text = msgNoLink
		return
	}
	if query.Message.Message == nil {
		return
	}
	chatID := query.Message.Message.Chat.ID
	if old, ok := a.pending.Take(chatID, time.Now()); ok && old.QuestionMessageID != 0 {
		if _, err := b.EditMessageText(ctx, &bot.EditMessageTextParams{
			ChatID:    chatID,
			MessageID: old.QuestionMessageID,
			Text:      msgCancelled,
		}); err != nil && !isNotModified(err) {
			log.Printf("edit old question %d: %v", old.QuestionMessageID, err)
		}
	}
	pending := Pending{Metric: metric, Date: dateISO, Expires: time.Now().Add(PendingTTL)}
	a.pending.Set(chatID, pending)
	answer.Text = fmt.Sprintf("Поле «%s»", Labels[metric])
	sent, err := b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      chatID,
		Text:        fmt.Sprintf(msgAskValue, Labels[metric]),
		ReplyMarkup: CancelKeyboard(metric, dateISO),
	})
	if err != nil {
		log.Printf("send question: %v", err)
		return
	}
	pending.QuestionMessageID = sent.ID
	a.pending.Set(chatID, pending)
}

// onCancel drops the pending field from the cancel button.
func (a *app) onCancel(ctx context.Context, b *bot.Bot, update *models.Update) {
	query := update.CallbackQuery
	if query == nil {
		return
	}
	answer := &bot.AnswerCallbackQueryParams{CallbackQueryID: query.ID, Text: msgCancelled}
	defer func() {
		if _, err := b.AnswerCallbackQuery(ctx, answer); err != nil {
			log.Printf("answer callback: %v", err)
		}
	}()
	if !isPrivateCallback(query) {
		return
	}
	chatID := query.Message.Message.Chat.ID
	if parts := strings.SplitN(query.Data, ":", 3); len(parts) == 3 {
		a.pending.ClearIf(chatID, parts[1], parts[2])
	} else {
		a.pending.Clear(chatID)
	}
	if _, err := b.EditMessageText(ctx, &bot.EditMessageTextParams{
		ChatID:    chatID,
		MessageID: query.Message.Message.ID,
		Text:      msgCancelled,
	}); err != nil && !isNotModified(err) {
		log.Printf("edit cancel message: %v", err)
	}
}

// onUnknownCallback answers any callback data no specific handler matched,
// so Telegram stops retrying the button.
func (a *app) onUnknownCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	query := update.CallbackQuery
	if query == nil {
		return
	}
	if _, err := b.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: query.ID}); err != nil {
		log.Printf("answer unknown callback: %v", err)
	}
}

// onDefault receives every text that matched no command: the value for the
// pending field, or a hint. It never guesses which field the person meant.
func (a *app) onDefault(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	if msg == nil {
		return
	}
	if !isPrivateMessage(msg) {
		a.send(ctx, b, msg.Chat.ID, msgPrivateOnly, nil)
		return
	}
	chatID := msg.Chat.ID
	link, err := a.client.FindLinkByTelegramID(ctx, telegramID(msg.From))
	if err != nil {
		log.Printf("find link: %v", err)
		a.send(ctx, b, chatID, msgPBUnavailable, nil)
		return
	}
	if link == nil {
		a.send(ctx, b, chatID, msgNoLink, nil)
		return
	}

	pending, ok := a.pending.Take(chatID, time.Now())
	if !ok {
		a.send(ctx, b, chatID, msgPickField, nil)
		return
	}
	plan := PlanText(&pending, msg.Text)
	switch plan.Kind {
	case PlanInvalid:
		// The field stays pending: the next message is another attempt.
		a.pending.Set(chatID, pending)
		a.send(ctx, b, chatID, plan.Error, nil)
	case PlanValue:
		if err := a.client.SaveDay(ctx, link.User, plan.Date, plan.Metric, plan.Value); err != nil {
			log.Printf("save day %s %s: %v", plan.Date, plan.Metric, err)
			// Nothing was written; keep the question open for a retry.
			a.pending.Set(chatID, pending)
			a.send(ctx, b, chatID, msgPBUnavailable, nil)
			return
		}
		a.pending.Clear(chatID)
		a.refreshCard(ctx, b, chatID, link, plan.Date)
		a.send(ctx, b, chatID, fmt.Sprintf(msgSavedValue, Labels[plan.Metric], plan.Value), nil)
	}
}

// register wires every handler. Commands use MatchTypeCommandStartOnly so a
// word that merely contains "/start" does not trigger them.
func register(b *bot.Bot, a *app) {
	b.RegisterHandler(bot.HandlerTypeMessageText, "start", bot.MatchTypeCommandStartOnly, a.onStart)
	b.RegisterHandler(bot.HandlerTypeMessageText, "today", bot.MatchTypeCommandStartOnly, a.onToday)
	b.RegisterHandler(bot.HandlerTypeMessageText, "yesterday", bot.MatchTypeCommandStartOnly, a.onYesterday)
	b.RegisterHandler(bot.HandlerTypeMessageText, "tz", bot.MatchTypeCommandStartOnly, a.onTZ)
	b.RegisterHandler(bot.HandlerTypeMessageText, "settings", bot.MatchTypeCommandStartOnly, a.onSettings)
	b.RegisterHandler(bot.HandlerTypeMessageText, "inactivity", bot.MatchTypeCommandStartOnly, a.onInactivity)
	b.RegisterHandler(bot.HandlerTypeMessageText, "unlink", bot.MatchTypeCommandStartOnly, a.onUnlink)
	// Catch-all last: specific callback handlers registered earlier win.
	b.RegisterHandler(bot.HandlerTypeCallbackQueryData, "", bot.MatchTypePrefix, a.onUnknownCallback)
}
