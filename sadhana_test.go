package main

import "testing"

func TestParseValueTimes(t *testing.T) {
	cases := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{"6:30", "06:30", false},
		{"06:30", "06:30", false},
		{"0:05", "00:05", false},
		{"23:59", "23:59", false},
		{"630", "", true},
		{"6:5", "", true},
		{"24:00", "", true},
		{"-1:00", "", true},
		{"", "", true},
	}
	for _, tc := range cases {
		got, err := ParseValue("wake_up_time", tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseValue(%q) = %q, want an error", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseValue(%q): %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseValue(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestParseValueRounds(t *testing.T) {
	cases := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{"16", "16", false},
		{"016", "16", false},
		{"0", "0", false},
		{"100", "100", false},
		{"161", "", true},
		{"-5", "", true},
		{"16.5", "", true},
		{"шестнадцать", "", true},
	}
	for _, tc := range cases {
		got, err := ParseValue("japa_rounds", tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseValue(%q) = %q, want an error", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseValue(%q): %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseValue(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestParseValueMinutes(t *testing.T) {
	cases := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{"45", "45", false},
		{"0", "0", false},
		{"1440", "1440", false},
		{"1441", "", true},
		{"-1", "", true},
		{"45 мин", "", true},
	}
	for _, tc := range cases {
		got, err := ParseValue("reading_minutes", tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseValue(%q) = %q, want an error", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseValue(%q): %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseValue(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestParseValueUnknownMetric(t *testing.T) {
	if _, err := ParseValue("coffee", "2"); err == nil {
		t.Fatal("want an error for an unknown metric")
	}
}

func TestMergeValuesKeepsOtherFields(t *testing.T) {
	filled := Values{"wake_up_time": "05:12", "sleep_time": "22:40"}
	merged := MergeValues(filled, "japa_rounds", "12")
	if merged["japa_rounds"] != "12" {
		t.Errorf("japa_rounds = %q", merged["japa_rounds"])
	}
	if merged["sleep_time"] != "22:40" || merged["wake_up_time"] != "05:12" {
		t.Errorf("other values lost: %v", merged)
	}
	if filled["japa_rounds"] != "" {
		t.Errorf("MergeValues mutated its input: %v", filled)
	}
}
