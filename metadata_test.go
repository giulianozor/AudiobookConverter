package main

import (
	"testing"
)

func TestParseDuration(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  float64
	}{
		{"integer seconds", "120", 120.0},
		{"fractional seconds", "1.5", 1.5},
		{"zero", "0", 0.0},
		{"empty string", "", 0.0},
		{"leading/trailing spaces", "  3.14  ", 3.14},
		{"invalid string", "not-a-number", 0.0},
		{"large duration", "36000.0", 36000.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseDuration(tt.input)
			if got != tt.want {
				t.Errorf("parseDuration(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestTagValue(t *testing.T) {
	tags := map[string]string{
		"album_artist": "Test Artist",
		"TITLE":        "Test Title",
		"track":        "  Spaced  ",
	}

	tests := []struct {
		name string
		keys []string
		want string
	}{
		{"exact key match", []string{"album_artist"}, "Test Artist"},
		{"case-insensitive match", []string{"Album_Artist"}, "Test Artist"},
		{"uppercase stored key", []string{"title"}, "Test Title"},
		{"value is trimmed", []string{"track"}, "Spaced"},
		{"first key wins", []string{"album_artist", "TITLE"}, "Test Artist"},
		{"second key used when first absent", []string{"missing", "TITLE"}, "Test Title"},
		{"no matching key", []string{"nonexistent"}, ""},
		{"empty keys", []string{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tagValue(tags, tt.keys...)
			if got != tt.want {
				t.Errorf("tagValue(%v) = %q, want %q", tt.keys, got, tt.want)
			}
		})
	}
}
