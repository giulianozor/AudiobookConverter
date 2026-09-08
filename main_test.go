package main

import (
	"testing"
)

func TestSanitizePath(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"no special chars", "Hello World", "Hello World"},
		{"forward slash", "path/to/file", "path_to_file"},
		{"backslash", `path\to\file`, "path_to_file"},
		{"colon", "author: name", "author_ name"},
		{"asterisk", "wild*card", "wild_card"},
		{"question mark", "what?", "what_"},
		{"double quote", `say "hello"`, "say _hello_"},
		{"less than", "a<b", "a_b"},
		{"greater than", "a>b", "a_b"},
		{"pipe", "a|b", "a_b"},
		{"leading/trailing spaces", "  hello  ", "hello"},
		{"empty string", "", ""},
		{"all special chars", `/\:*?"<>|`, "_________"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizePath(tt.input)
			if got != tt.want {
				t.Errorf("sanitizePath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		name  string
		input float64
		want  string
	}{
		{"zero", 0, "00:00:00"},
		{"one second", 1, "00:00:01"},
		{"one minute", 60, "00:01:00"},
		{"one hour", 3600, "01:00:00"},
		{"mixed", 3661, "01:01:01"},
		{"negative becomes zero", -5, "00:00:00"},
		{"large value", 86399, "23:59:59"},
		{"fractional truncated", 1.9, "00:00:01"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatDuration(tt.input)
			if got != tt.want {
				t.Errorf("formatDuration(%v) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
