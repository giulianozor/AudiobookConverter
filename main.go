package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

func main() {
	var inputZip string
	flag.StringVar(&inputZip, "input", "", "Input zip, 7z, rar file or folder containing MP3s (required)")
	flag.StringVar(&inputZip, "i", "", "Shorthand for -input")
	var bitrate string
	flag.StringVar(&bitrate, "bitrate", "128k", "Output audio bitrate (e.g., 128k, 64k, 256k)")
	flag.StringVar(&bitrate, "b", "128k", "Shorthand for -bitrate")
	var outputDir string
	flag.StringVar(&outputDir, "output", ".", "Base output directory")
	flag.StringVar(&outputDir, "o", ".", "Shorthand for -output")
	var authorOverride string
	flag.StringVar(&authorOverride, "author", "", "Override the author name from metadata")
	flag.StringVar(&authorOverride, "a", "", "Shorthand for -author")
	var titleOverride string
	flag.StringVar(&titleOverride, "title", "", "Override the book title from metadata")
	flag.StringVar(&titleOverride, "t", "", "Shorthand for -title")
	var skip000 bool
	flag.BoolVar(&skip000, "skip000", true, "Skip 000.mp3 (intro file) and *CILP.mp3 if present in the archive")
	flag.BoolVar(&skip000, "s", true, "Shorthand for -skip000")
	var verbose bool
	flag.BoolVar(&verbose, "verbose", false, "Print concat list, metadata and ffmpeg command; ask for confirmation")
	flag.BoolVar(&verbose, "v", false, "Shorthand for -verbose")
	flag.Parse()

	if inputZip == "" {
		fmt.Fprintln(os.Stderr, "Error: -input flag is required")
		flag.Usage()
		os.Exit(1)
	}

	// Check that ffmpeg and ffprobe are available.
	if err := checkDependencies(); err != nil {
		log.Fatalf("Dependency check failed: %v", err)
	}

	// Create a temporary working directory under ./tmp so large archives
	// never fill up the system /tmp partition.
	if err := os.MkdirAll("./tmp", 0o755); err != nil {
		log.Fatalf("Failed to create ./tmp: %v", err)
	}
	tmpDir, err := os.MkdirTemp("./tmp", "audiobookconverter-*")
	if err != nil {
		log.Fatalf("Failed to create temp dir: %v", err)
	}

	// Intercept Ctrl-C (SIGINT), SIGTERM, and SIGHUP so the temporary
	// directory is always removed even when the user aborts early.
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sigChan
		fmt.Fprintln(os.Stderr, "\nInterrupted – cleaning up temporary files…")
		if err := os.RemoveAll(tmpDir); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to remove temp dir %s: %v\n", tmpDir, err)
		}
		os.Exit(1)
	}()

	// run() contains all logic that may fail after tmpDir is created.
	// We call os.RemoveAll explicitly so it always runs even when the
	// program exits via os.Exit inside log.Fatal.
	code := run(inputZip, bitrate, outputDir, authorOverride, titleOverride, skip000, verbose, tmpDir)

	// Stop signal handling before the normal cleanup so the goroutine does
	// not race with the removal below.
	signal.Stop(sigChan)

	if err := os.RemoveAll(tmpDir); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to remove temp dir %s: %v\n", tmpDir, err)
	}

	os.Exit(code)
}

// run executes the full conversion pipeline and returns 0 on success or 1 on
// failure.  It never calls os.Exit itself so that main() can always clean up
// the temporary directory before exiting.
func run(inputZip, bitrate, outputDir, authorOverride, titleOverride string, skip000, verbose bool, tmpDir string) int {
	// Determine whether the input is a directory of MP3s or a zip archive.
	info, err := os.Stat(inputZip)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot access input %q: %v\n", inputZip, err)
		return 1
	}

	var mp3Files []string
	if info.IsDir() {
		fmt.Printf("Collecting MP3s from %s...\n", inputZip)
		mp3Files, err = collectMP3sFromDir(inputZip, skip000)
	} else {
		ext := strings.ToLower(filepath.Ext(inputZip))
		switch ext {
		case ".7z":
			fmt.Printf("Extracting MP3s from %s...\n", inputZip)
			mp3Files, err = extractMP3sFrom7z(inputZip, tmpDir, skip000)
		case ".rar":
			fmt.Printf("Extracting MP3s from %s...\n", inputZip)
			mp3Files, err = extractMP3sFromRar(inputZip, tmpDir, skip000)
		case ".zip":
			fmt.Printf("Extracting MP3s from %s...\n", inputZip)
			mp3Files, err = extractMP3sFromZip(inputZip, tmpDir, skip000)
		default:
			fmt.Fprintf(os.Stderr, "Error: unsupported file format %q (supported: .zip, .7z, .rar)\n", ext)
			return 1
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to get MP3s: %v\n", err)
		return 1
	}
	if len(mp3Files) == 0 {
		fmt.Fprintln(os.Stderr, "Error: no MP3 files found")
		return 1
	}
	fmt.Printf("Found %d MP3 file(s)\n", len(mp3Files))

	// Read book-level metadata from the first track.
	fmt.Println("Reading metadata...")
	meta, err := getBookMetadata(mp3Files[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to read metadata: %v\n", err)
		return 1
	}

	// Extract embedded cover art (best-effort; absence is not fatal).
	coverFile := extractCoverArt(mp3Files[0], tmpDir)

	// Apply CLI overrides for author and title.
	if authorOverride != "" {
		meta.Author = authorOverride
	}
	if titleOverride != "" {
		meta.Title = titleOverride
	}

	// Build the chapter list (one chapter per MP3).
	chapters, totalDuration, err := buildChapters(mp3Files)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to build chapter info: %v\n", err)
		return 1
	}

	fmt.Printf("Title:    %s\n", meta.Title)
	fmt.Printf("Author:   %s\n", meta.Author)
	fmt.Printf("Chapters: %d\n", len(chapters))
	fmt.Printf("Duration: %s\n", formatDuration(totalDuration))

	// Determine output path: <outputDir>/<author>/<title>/<title>.m4b
	author := sanitizePath(meta.Author)
	title := sanitizePath(meta.Title)
	if author == "" {
		author = "Unknown_Author"
	}
	if title == "" {
		title = "Unknown_Title"
	}

	outPath := filepath.Join(outputDir, author, title, title+".m4b")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to create output directory: %v\n", err)
		return 1
	}
	fmt.Printf("Output:   %s\n\n", outPath)

	// Run the conversion.
	if err := convertToM4B(mp3Files, chapters, meta, coverFile, totalDuration, outPath, bitrate, tmpDir, verbose); err != nil {
		fmt.Fprintf(os.Stderr, "Error: conversion failed: %v\n", err)
		return 1
	}

	fmt.Printf("\nConversion complete: %s\n", outPath)
	return 0
}

// checkDependencies verifies that ffmpeg and ffprobe are on PATH.
func checkDependencies() error {
	for _, dep := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(dep); err != nil {
			return fmt.Errorf("%s not found in PATH – please install FFmpeg", dep)
		}
	}
	return nil
}

// sanitizePath replaces characters that are invalid in directory/file names.
func sanitizePath(s string) string {
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	return strings.TrimSpace(replacer.Replace(s))
}

// formatDuration converts a duration in seconds to "HH:MM:SS" notation.
func formatDuration(secs float64) string {
	if secs < 0 {
		secs = 0
	}
	total := int(secs)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}

// askConfirmation prints a yes/no prompt and returns true only when the user
// types "y" or "yes" (case-insensitive).
func askConfirmation(prompt string) bool {
	fmt.Printf("%s [y/N] ", prompt)
	scanner := bufio.NewScanner(os.Stdin)
	if scanner.Scan() {
		answer := strings.TrimSpace(strings.ToLower(scanner.Text()))
		return answer == "y" || answer == "yes"
	}
	return false
}
