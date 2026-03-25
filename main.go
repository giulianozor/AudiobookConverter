package main

import (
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
	defer os.RemoveAll(tmpDir)

	// Extract MP3 files from the zip in sorted order.
	fmt.Printf("Extracting MP3s from %s...\n", *inputZip)
	mp3Files, err := extractMP3sFromZip(*inputZip, tmpDir)
	if err != nil {
		log.Fatalf("Failed to extract MP3s: %v", err)
	}
	if len(mp3Files) == 0 {
		log.Fatal("No MP3 files found in the zip archive")
	}
	fmt.Printf("Found %d MP3 file(s)\n", len(mp3Files))

	// Read book-level metadata from the first track.
	fmt.Println("Reading metadata...")
	meta, err := getBookMetadata(mp3Files[0])
	if err != nil {
		log.Fatalf("Failed to read metadata: %v", err)
	}

	// Extract embedded cover art (best-effort; absence is not fatal).
	coverFile, _ := extractCoverArt(mp3Files[0], tmpDir)

	// Build the chapter list (one chapter per MP3).
	chapters, totalDuration, err := buildChapters(mp3Files)
	if err != nil {
		log.Fatalf("Failed to build chapter info: %v", err)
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

	outPath := filepath.Join(*outputDir, author, title+".m4b")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}
	fmt.Printf("Output:   %s\n\n", outPath)

	// Run the conversion.
	if err := convertToM4B(mp3Files, chapters, meta, coverFile, totalDuration, outPath, *bitrate, tmpDir); err != nil {
		log.Fatalf("Conversion failed: %v", err)
	}

	fmt.Printf("\nConversion complete: %s\n", outPath)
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
