package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEscapeMeta(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"no special chars", "Hello World", "Hello World"},
		{"backslash", `a\b`, `a\\b`},
		{"equals sign", "a=b", `a\=b`},
		{"semicolon", "a;b", `a\;b`},
		{"hash", "a#b", `a\#b`},
		{"newline", "a\nb", "a\\\nb"},
		{"multiple specials", `a=b;c#d\e`, `a\=b\;c\#d\\e`},
		{"empty string", "", ""},
		{"only special chars", `=;#\`, `\=\;\#\\`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := escapeMeta(tt.input)
			if got != tt.want {
				t.Errorf("escapeMeta(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestBuildFFmpegArgs(t *testing.T) {
	t.Run("without cover", func(t *testing.T) {
		args := buildFFmpegArgs("concat.txt", "", "meta.ffmeta", "128k", "out.m4b")

		// Must contain the concat input
		if !containsSeq(args, []string{"-f", "concat", "-safe", "0", "-i", "concat.txt"}) {
			t.Errorf("args missing concat input section: %v", args)
		}
		// Must NOT map a video stream
		for i, a := range args {
			if a == "-map" && i+1 < len(args) && args[i+1] == "1:v" {
				t.Errorf("unexpected video map in args: %v", args)
			}
		}
		// Output path must be last
		if args[len(args)-1] != "out.m4b" {
			t.Errorf("last arg should be output path, got %q", args[len(args)-1])
		}
		// Bitrate
		if !containsSeq(args, []string{"-b:a", "128k"}) {
			t.Errorf("args missing bitrate: %v", args)
		}
		// map_metadata index should be 1 (no cover)
		if !containsSeq(args, []string{"-map_metadata", "1"}) {
			t.Errorf("args missing -map_metadata 1: %v", args)
		}
	})

	t.Run("with cover", func(t *testing.T) {
		args := buildFFmpegArgs("concat.txt", "cover.jpg", "meta.ffmeta", "64k", "out.m4b")

		// Must contain cover input
		if !containsSeq(args, []string{"-i", "cover.jpg"}) {
			t.Errorf("args missing cover input: %v", args)
		}
		// Must map video stream
		if !containsSeq(args, []string{"-map", "1:v"}) {
			t.Errorf("args missing video map: %v", args)
		}
		// map_metadata index should be 2 (with cover)
		if !containsSeq(args, []string{"-map_metadata", "2"}) {
			t.Errorf("args missing -map_metadata 2: %v", args)
		}
		// Cover codec
		if !containsSeq(args, []string{"-c:v", "copy"}) {
			t.Errorf("args missing -c:v copy: %v", args)
		}
	})
}

// containsSeq reports whether slice contains the consecutive subsequence seq.
func containsSeq(slice, seq []string) bool {
	if len(seq) == 0 {
		return true
	}
outer:
	for i := range slice {
		if i+len(seq) > len(slice) {
			break
		}
		for j, s := range seq {
			if slice[i+j] != s {
				continue outer
			}
		}
		return true
	}
	return false
}

func TestFormatDurationHMS(t *testing.T) {
	tests := []struct {
		name  string
		input time.Duration
		want  string
	}{
		{"zero", 0, "00:00:00"},
		{"one second", time.Second, "00:00:01"},
		{"one minute", time.Minute, "00:01:00"},
		{"one hour", time.Hour, "01:00:00"},
		{"mixed", time.Hour + time.Minute + time.Second, "01:01:01"},
		{"negative becomes zero", -time.Second, "00:00:00"},
		{"23h59m59s", 23*time.Hour + 59*time.Minute + 59*time.Second, "23:59:59"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatDurationHMS(tt.input)
			if got != tt.want {
				t.Errorf("formatDurationHMS(%v) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name  string
		input string
		n     int
		want  string
	}{
		{"short string no truncation", "hello", 10, "hello"},
		{"exact length no truncation", "hello", 5, "hello"},
		{"truncated with ellipsis", "hello world", 8, "hello w…"},
		{"truncate to 1", "hello", 1, "…"},
		{"empty string", "", 5, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := truncate(tt.input, tt.n)
			if got != tt.want {
				t.Errorf("truncate(%q, %d) = %q, want %q", tt.input, tt.n, got, tt.want)
			}
		})
	}
}

func TestWriteConcatFile(t *testing.T) {
	tmpDir := t.TempDir()
	concatPath := filepath.Join(tmpDir, "concat.txt")

	mp3Files := []string{
		"/path/to/track1.mp3",
		"/path/to/track2.mp3",
		"/path/with spaces/track3.mp3",
		"/path/with'quote/track4.mp3",
	}

	if err := writeConcatFile(concatPath, mp3Files); err != nil {
		t.Fatalf("writeConcatFile returned error: %v", err)
	}

	data, err := os.ReadFile(concatPath)
	if err != nil {
		t.Fatalf("reading concat file: %v", err)
	}

	content := string(data)

	// Must start with the ffconcat header.
	if !strings.HasPrefix(content, "ffconcat version 1.0\n") {
		t.Errorf("concat file does not start with ffconcat header:\n%s", content)
	}

	// Each file should appear somewhere in the content (single quotes in
	// paths are shell-escaped to '\'' so we check the escaped form).
	for _, f := range mp3Files {
		escaped := strings.ReplaceAll(f, "'", "'\\''")
		if !strings.Contains(content, escaped) {
			t.Errorf("concat file missing entry for %q (escaped: %q):\n%s", f, escaped, content)
		}
	}
}

func TestWriteFFMetadata(t *testing.T) {
	tmpDir := t.TempDir()
	metaPath := filepath.Join(tmpDir, "meta.ffmeta")

	meta := &BookMetadata{
		Author: "Test Author",
		Title:  "Test Book",
	}
	chapters := []Chapter{
		{Title: "Chapter One", Start: 0, End: 300},
		{Title: "Chapter Two", Start: 300, End: 600},
	}

	if err := writeFFMetadata(metaPath, meta, chapters); err != nil {
		t.Fatalf("writeFFMetadata returned error: %v", err)
	}

	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("reading ffmetadata file: %v", err)
	}

	content := string(data)

	// Must start with the ffmetadata header.
	if !strings.HasPrefix(content, ";FFMETADATA1\n") {
		t.Errorf("ffmetadata file does not start with header:\n%s", content)
	}

	// Book-level tags.
	if !strings.Contains(content, "title=Test Book") {
		t.Errorf("ffmetadata missing title tag:\n%s", content)
	}
	if !strings.Contains(content, "artist=Test Author") {
		t.Errorf("ffmetadata missing artist tag:\n%s", content)
	}

	// Chapter blocks.
	if !strings.Contains(content, "[CHAPTER]") {
		t.Errorf("ffmetadata missing [CHAPTER] block:\n%s", content)
	}
	if !strings.Contains(content, "title=Chapter One") {
		t.Errorf("ffmetadata missing Chapter One title:\n%s", content)
	}
	if !strings.Contains(content, "title=Chapter Two") {
		t.Errorf("ffmetadata missing Chapter Two title:\n%s", content)
	}

	// Timestamps are in milliseconds.
	if !strings.Contains(content, "START=0") {
		t.Errorf("ffmetadata missing START=0:\n%s", content)
	}
	if !strings.Contains(content, "END=300000") {
		t.Errorf("ffmetadata missing END=300000:\n%s", content)
	}
	if !strings.Contains(content, "START=300000") {
		t.Errorf("ffmetadata missing START=300000:\n%s", content)
	}
}

func TestWriteFFMetadataEmptyMeta(t *testing.T) {
	tmpDir := t.TempDir()
	metaPath := filepath.Join(tmpDir, "meta.ffmeta")

	meta := &BookMetadata{}
	if err := writeFFMetadata(metaPath, meta, nil); err != nil {
		t.Fatalf("writeFFMetadata with empty meta returned error: %v", err)
	}

	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("reading ffmetadata file: %v", err)
	}

	content := string(data)

	// Header must still be present.
	if !strings.HasPrefix(content, ";FFMETADATA1\n") {
		t.Errorf("ffmetadata file does not start with header:\n%s", content)
	}
	// No title or artist tags when empty.
	if strings.Contains(content, "title=") {
		t.Errorf("ffmetadata unexpectedly contains title tag:\n%s", content)
	}
}

func TestParseAndDisplayProgress(t *testing.T) {
	chapters := []Chapter{
		{Title: "Chapter 1", Start: 0, End: 300},
		{Title: "Chapter 2", Start: 300, End: 600},
	}
	totalDuration := 600.0

	// Feed progress events to parseAndDisplayProgress via a pipe.
	progressInput := strings.Join([]string{
		"out_time_us=150000000",
		"speed=1.5x",
		"progress=continue",
		"out_time_us=600000000",
		"speed=2.0x",
		"progress=end",
	}, "\n") + "\n"

	r := strings.NewReader(progressInput)

	// Should not panic and should consume all input without error.
	parseAndDisplayProgress(r, chapters, totalDuration, time.Now())
}
