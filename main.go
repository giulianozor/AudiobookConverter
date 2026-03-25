package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	inputZip := flag.String("input", "", "Input zip file containing MP3s (required)")
	bitrate := flag.String("bitrate", "128k", "Output audio bitrate (e.g., 128k, 64k, 256k)")
	outputDir := flag.String("output", ".", "Base output directory")
	var verbose bool
	flag.BoolVar(&verbose, "verbose", false, "Print concat list, metadata and ffmpeg command; ask for confirmation")
	flag.BoolVar(&verbose, "v", false, "Shorthand for -verbose")
	flag.Parse()

	if *inputZip == "" {
		fmt.Fprintln(os.Stderr, "Error: -input flag is required")
		flag.Usage()
		os.Exit(1)
	}

	// Check that ffmpeg and ffprobe are available.
	if err := checkDependencies(); err != nil {
		log.Fatalf("Dependency check failed: %v", err)
	}

	// Create a temporary working directory.
	tmpDir, err := os.MkdirTemp("", "audiobookconverter-*")
	if err != nil {
		log.Fatalf("Failed to create temp dir: %v", err)
	}

	// run() contains all logic that may fail after tmpDir is created.
	// We call os.RemoveAll explicitly so it always runs even when the
	// program exits via os.Exit inside log.Fatal.
	code := run(*inputZip, *bitrate, *outputDir, verbose, tmpDir)

	if err := os.RemoveAll(tmpDir); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to remove temp dir %s: %v\n", tmpDir, err)
	}

	os.Exit(code)
}

// run executes the full conversion pipeline and returns 0 on success or 1 on
// failure.  It never calls os.Exit itself so that main() can always clean up
// the temporary directory before exiting.
func run(inputZip, bitrate, outputDir string, verbose bool, tmpDir string) int {
	// Extract MP3 files from the zip in sorted order.
	fmt.Printf("Extracting MP3s from %s...\n", inputZip)
	mp3Files, err := extractMP3sFromZip(inputZip, tmpDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to extract MP3s: %v\n", err)
		return 1
	}
	if len(mp3Files) == 0 {
		fmt.Fprintln(os.Stderr, "Error: no MP3 files found in the zip archive")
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
	coverFile, _ := extractCoverArt(mp3Files[0], tmpDir)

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

	// Determine output path: <outputDir>/<author>/<title>.m4b
	author := sanitizePath(meta.Author)
	title := sanitizePath(meta.Title)
	if author == "" {
		author = "Unknown_Author"
	}
	if title == "" {
		title = "Unknown_Title"
	}

	outPath := filepath.Join(outputDir, author, title+".m4b")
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
