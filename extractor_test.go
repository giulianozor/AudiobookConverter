package main

import (
	"testing"
)

func TestNaturalLess(t *testing.T) {
	tests := []struct {
		name string
		a    string
		b    string
		want bool
	}{
		{"equal strings", "abc", "abc", false},
		{"alphabetical a < b", "apple", "banana", true},
		{"alphabetical b > a", "banana", "apple", false},
		{"numeric 2 < 10", "track2.mp3", "track10.mp3", true},
		{"numeric 10 > 2", "track10.mp3", "track2.mp3", false},
		{"numeric equal then suffix", "track10a", "track10b", true},
		{"pure digits 1 < 2", "1", "2", true},
		{"pure digits 9 < 10", "9", "10", true},
		{"pure digits 10 > 9", "10", "9", false},
		{"empty vs non-empty", "", "a", true},
		{"non-empty vs empty", "a", "", false},
		{"both empty", "", "", false},
		{"leading zeros 007 < 10", "007.mp3", "010.mp3", true},
		{"mixed alpha-num", "a1b", "a2b", true},
		{"same prefix different length", "track1", "track1extra", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := naturalLess(tt.a, tt.b)
			if got != tt.want {
				t.Errorf("naturalLess(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}
