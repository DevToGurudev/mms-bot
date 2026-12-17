package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Labels are the six fields as the card names them. The order is Metrics'
// order: wake-up first, sleep last, the same order the portal form uses.
var Labels = map[string]string{
	"wake_up_time":          "Подъём",
	"japa_rounds":           "Круги",
	"rounds_completed_time": "Окончание кругов",
	"reading_minutes":       "Чтение",
	"lecture_minutes":       "Лекция",
	"sleep_time":            "Сон",
}

// ShortLabels fit the inline keyboard: six buttons, three per row.
var ShortLabels = map[string]string{
	"wake_up_time":          "Подъём",
	"japa_rounds":           "Круги",
	"rounds_completed_time": "Окончание",
	"reading_minutes":       "Чтение",
	"lecture_minutes":       "Лекция",
	"sleep_time":            "Сон",
}

var timePattern = regexp.MustCompile(`^(\d{1,2}):([0-5]\d)$`)
var integerPattern = regexp.MustCompile(`^\d{1,4}$`)

// EmptyValues is a day with nothing filled; every metric is present so the
// card renders six dashes instead of six missing keys.
func EmptyValues() Values {
	values := Values{}
	for _, metric := range Metrics {
		values[metric] = ""
	}
	return values
}

func isMetric(metric string) bool {
	for _, name := range Metrics {
		if name == metric {
			return true
		}
	}
	return false
}

// ParseValue validates and canonicalises one typed value, using the same
// rules as pb_hooks/public-sadhana.pb.js: times are HH:MM, rounds 0-100,
// minutes 0-1440. Nothing is guessed — "630" is refused, not read as 6:30.
func ParseValue(metric, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("пустое значение")
	}
	switch metric {
	case "wake_up_time", "rounds_completed_time", "sleep_time":
		match := timePattern.FindStringSubmatch(value)
		if match == nil {
			return "", fmt.Errorf("формат ЧЧ:ММ")
		}
		hour, err := strconv.Atoi(match[1])
		if err != nil || hour > 23 {
			return "", fmt.Errorf("формат ЧЧ:ММ")
		}
		return fmt.Sprintf("%02d:%s", hour, match[2]), nil
	case "japa_rounds":
		number, err := wholeNumber(value, 100)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(number), nil
	case "reading_minutes", "lecture_minutes":
		number, err := wholeNumber(value, 1440)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(number), nil
	default:
		return "", fmt.Errorf("неизвестное поле")
	}
}

func wholeNumber(value string, max int) (int, error) {
	if !integerPattern.MatchString(value) {
		return 0, fmt.Errorf("целое число от 0 до %d", max)
	}
	number, err := strconv.Atoi(value)
	if err != nil || number > max {
		return 0, fmt.Errorf("целое число от 0 до %d", max)
	}
	return number, nil
}

// MergeValues copies the day and replaces one metric: the portal row must
// keep the other five values, never lose them.
func MergeValues(values Values, metric, value string) Values {
	merged := Values{}
	for name, current := range values {
		merged[name] = current
	}
	merged[metric] = value
	return merged
}
