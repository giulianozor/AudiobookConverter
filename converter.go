package main

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// convertToM4B orchestrates the full conversion pipeline:
//  1. Write an ffconcat list file.
//  2. Write an ffmetadata file with book tags and chapter markers.
//  3. In verbose mode, display both files and the ffmpeg command, then
//     ask the user to confirm before proceeding.
//  4. Invoke ffmpeg, streaming progress to the terminal.
func convertToM4B(mp3Files []string, chapters []Chapter, meta *BookMetadata, coverFile string, totalDuration float64, outputPath, bitrate, tmpDir string, verbose bool) error {
	concatFile := filepath.Join(tmpDir, "concat.txt")
	if err := writeConcatFile(concatFile, mp3Files); err != nil {
		return fmt.Errorf("writing concat file: %w", err)
	}

	metaFile := filepath.Join(tmpDir, "metadata.ffmeta")
	if err := writeFFMetadata(metaFile, meta, chapters); err != nil {
		return fmt.Errorf("writing ffmetadata: %w", err)
	}

	args := buildFFmpegArgs(concatFile, coverFile, metaFile, bitrate, outputPath)

	if verbose {
		if err := printVerboseInfo(concatFile, metaFile, args); err != nil {
			return err
		}
		if !askConfirmation("Proceed with conversion?") {
			return fmt.Errorf("conversion cancelled by user")
		}
		fmt.Println()
	}

	return runFFmpegWithProgress(args, chapters, totalDuration)
}

// writeConcatFile writes an ffconcat list that references each MP3 path.
func writeConcatFile(path string, mp3Files []string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	fmt.Fprintln(f, "ffconcat version 1.0")
	for _, mp3 := range mp3Files {
		// Use absolute path; single-quote characters in paths are escaped.
		abs, err := filepath.Abs(mp3)
		if err != nil {
			return err
		}
		// ffconcat expects the path surrounded by single quotes if it
		// contains spaces; the safest approach is to escape single quotes.
		escaped := strings.ReplaceAll(abs, "'", "'\\''")
		fmt.Fprintf(f, "file '%s'\n", escaped)
	}
	return nil
}

// writeFFMetadata writes an FFmpeg metadata file (FFMETADATA1 format) that
// includes book-level tags and one [CHAPTER] block per chapter.
// Timestamps are expressed in milliseconds (TIMEBASE=1/1000).
func writeFFMetadata(path string, meta *BookMetadata, chapters []Chapter) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	fmt.Fprintln(f, ";FFMETADATA1")
	if meta.Title != "" {
		fmt.Fprintf(f, "title=%s\n", escapeMeta(meta.Title))
		fmt.Fprintf(f, "album=%s\n", escapeMeta(meta.Title))
	}
	if meta.Author != "" {
		fmt.Fprintf(f, "artist=%s\n", escapeMeta(meta.Author))
		fmt.Fprintf(f, "album_artist=%s\n", escapeMeta(meta.Author))
	}
	fmt.Fprintln(f)

	for _, ch := range chapters {
		startMs := int64(math.Round(ch.Start * 1000))
		endMs := int64(math.Round(ch.End * 1000))
		fmt.Fprintln(f, "[CHAPTER]")
		fmt.Fprintln(f, "TIMEBASE=1/1000")
		fmt.Fprintf(f, "START=%d\n", startMs)
		fmt.Fprintf(f, "END=%d\n", endMs)
		fmt.Fprintf(f, "title=%s\n", escapeMeta(ch.Title))
		fmt.Fprintln(f)
	}
	return nil
}

// escapeMeta escapes special characters in ffmetadata values
// ('=', ';', '#', '\\', '\n' must be backslash-escaped).
func escapeMeta(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "=", "\\=")
	s = strings.ReplaceAll(s, ";", "\\;")
	s = strings.ReplaceAll(s, "#", "\\#")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

// buildFFmpegArgs constructs the argument slice for the ffmpeg invocation.
//
// Input layout:
//   - 0: concat list  (audio source)
//   - 1: cover image  (optional)
//   - 1 or 2: ffmetadata file
func buildFFmpegArgs(concatFile, coverFile, metaFile, bitrate, outputPath string) []string {
	args := []string{
		"-y",
		"-f", "concat", "-safe", "0", "-i", concatFile,
	}

	metaIdx := 1
	if coverFile != "" {
		args = append(args, "-i", coverFile)
		metaIdx = 2
	}

	args = append(args, "-f", "ffmetadata", "-i", metaFile)

	// Map audio from the concat input.
	args = append(args, "-map", "0:a")

	// Map cover art if present.
	if coverFile != "" {
		args = append(args, "-map", "1:v")
	}

	// Apply the ffmetadata as global metadata.
	args = append(args, "-map_metadata", strconv.Itoa(metaIdx))

	// Audio codec settings.
	args = append(args, "-c:a", "aac", "-b:a", bitrate)

	// Cover art codec and disposition.
	if coverFile != "" {
		args = append(args, "-c:v", "copy", "-disposition:v:0", "attached_pic")
	}

	args = append(args,
		"-movflags", "+faststart",
		"-nostdin",
		"-loglevel", "error",
		"-progress", "pipe:1",
		outputPath,
	)
	return args
}

// runFFmpegWithProgress starts ffmpeg, parses its machine-readable progress
// output from stdout, and prints a live progress line to the terminal.
func runFFmpegWithProgress(args []string, chapters []Chapter, totalDuration float64) error {
	cmd := exec.Command("ffmpeg", args...)

	// Let ffmpeg's error log flow through to the terminal.
	cmd.Stderr = os.Stderr

	// Capture ffmpeg's machine-readable progress on stdout.
	progressPipe, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("creating stdout pipe: %w", err)
	}

	startTime := time.Now()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting ffmpeg: %w", err)
	}

	// Parse and display progress in a dedicated goroutine.
	done := make(chan struct{})
	go func() {
		defer close(done)
		parseAndDisplayProgress(progressPipe, chapters, totalDuration, startTime)
	}()

	cmdErr := cmd.Wait()
	<-done

	return cmdErr
}

// parseAndDisplayProgress reads key=value pairs from ffmpeg's -progress output
// and rewrites the terminal progress line on every "progress=continue" event.
func parseAndDisplayProgress(r io.Reader, chapters []Chapter, totalDuration float64, startTime time.Time) {
	scanner := bufio.NewScanner(r)

	var (
		outTimeUs int64
		speed     float64 = 1.0
	)

	for scanner.Scan() {
		line := scanner.Text()
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key, val := kv[0], kv[1]

		switch key {
		case "out_time_us":
			if n, err := strconv.ParseInt(val, 10, 64); err == nil {
				outTimeUs = n
			}
		case "speed":
			clean := strings.TrimSuffix(strings.TrimSpace(val), "x")
			if f, err := strconv.ParseFloat(clean, 64); err == nil && f > 0 {
				speed = f
			}
		case "progress":
			printProgress(outTimeUs, speed, chapters, totalDuration, startTime)
			if val == "end" {
				fmt.Println()
			}
		}
	}
}

// printProgress writes a single overwriting progress line to stdout.
func printProgress(outTimeUs int64, speed float64, chapters []Chapter, totalDuration float64, startTime time.Time) {
	currentSec := float64(outTimeUs) / 1e6

	// Determine the current chapter index.
	chapterIdx := 0
	for i, ch := range chapters {
		if currentSec >= ch.Start {
			chapterIdx = i
		}
	}

	// Percentage complete.
	pct := 0.0
	if totalDuration > 0 {
		pct = math.Min(currentSec/totalDuration*100, 100)
	}

	elapsed := time.Since(startTime)

	// Estimated time remaining.
	var etaStr string
	if speed > 0 && totalDuration > 0 {
		remaining := (totalDuration - currentSec) / speed
		if remaining < 0 {
			remaining = 0
		}
		etaStr = formatDurationHMS(time.Duration(remaining * float64(time.Second)))
	} else {
		etaStr = "--:--:--"
	}

	chTitle := ""
	if len(chapters) > 0 {
		chTitle = chapters[chapterIdx].Title
	}

	line := fmt.Sprintf(
		"\rCh %d/%d %-30s | Pos: %s/%s (%.1f%%) | Speed: %.2fx | Elapsed: %s | ETA: %s",
		chapterIdx+1,
		len(chapters),
		truncate(fmt.Sprintf("%q", chTitle), 30),
		formatDuration(currentSec),
		formatDuration(totalDuration),
		pct,
		speed,
		formatDurationHMS(elapsed),
		etaStr,
	)

	// Pad the line to overwrite any longer previous output.
	fmt.Printf("%-120s", line)
}

// formatDurationHMS formats a time.Duration as HH:MM:SS.
func formatDurationHMS(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}

// truncate shortens s to at most n bytes, appending "…" if truncated.
// It respects UTF-8 rune boundaries so the result is always valid.
func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	// Reserve 3 bytes for the ellipsis "…" (U+2026).
	if n <= 3 {
		return "…"
	}
	i := n - 3
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i] + "…"
}

// printVerboseInfo prints the contents of the concat and ffmetadata files and
// the full ffmpeg command that will be executed.
func printVerboseInfo(concatFile, metaFile string, args []string) error {
	separator := strings.Repeat("─", 60)

	// --- Concat file ---
	fmt.Println(separator)
	fmt.Println("Concat file list:")
	fmt.Println(separator)
	if err := printFileContents(concatFile); err != nil {
		return fmt.Errorf("reading concat file: %w", err)
	}

	// --- FFmetadata file ---
	fmt.Println(separator)
	fmt.Println("FFmetadata:")
	fmt.Println(separator)
	if err := printFileContents(metaFile); err != nil {
		return fmt.Errorf("reading metadata file: %w", err)
	}

	// --- FFmpeg command ---
	fmt.Println(separator)
	fmt.Println("FFmpeg command:")
	fmt.Println(separator)
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, "ffmpeg")
	parts = append(parts, args...)
	fmt.Println("  " + strings.Join(parts, " "))
	fmt.Println(separator)
	fmt.Println()
	return nil
}

// printFileContents reads a file and writes its contents to stdout.
func printFileContents(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fmt.Print(string(data))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		fmt.Println()
	}
	return nil
}
