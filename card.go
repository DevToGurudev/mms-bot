package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-telegram/bot/models"
)

var monthNames = [...]string{
	"января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

// RenderCard is the whole day in one message: a header with the date and six
// labelled values. Empty fields stay visible as a dash, so a person can see
// what is still missing without opening the portal.
func RenderCard(date time.Time, values Values) string {
	var text strings.Builder
	fmt.Fprintf(&text, "Садхана · %d %s\n", date.Day(), monthNames[int(date.Month())-1])
	for _, metric := range Metrics {
		fmt.Fprintf(&text, "%s: %s\n", Labels[metric], cardValue(metric, values[metric]))
	}
	return strings.TrimRight(text.String(), "\n")
}

func cardValue(metric, value string) string {
	if value == "" {
		return "—"
	}
	if metric == "reading_minutes" || metric == "lecture_minutes" {
		return value + " мин"
	}
	return value
}

// CardKeyboard puts one button per field, three per row. The date is baked
// into every callback, so a card for yesterday keeps writing to yesterday
// even after midnight.
func CardKeyboard(dateISO string) *models.InlineKeyboardMarkup {
	rows := make([][]models.InlineKeyboardButton, 0, 2)
	row := make([]models.InlineKeyboardButton, 0, 3)
	for _, metric := range Metrics {
		row = append(row, models.InlineKeyboardButton{
			Text:         ShortLabels[metric],
			CallbackData: "f:" + metric + ":" + dateISO,
		})
		if len(row) == 3 {
			rows = append(rows, row)
			row = make([]models.InlineKeyboardButton, 0, 3)
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// CancelKeyboard is the single button under the "send the value" question.
// The field and date are embedded so an old cancel button cannot drop a newer
// pending question.
func CancelKeyboard(metric, dateISO string) *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
		{Text: "Отмена", CallbackData: "x:" + metric + ":" + dateISO},
	}}}
}
