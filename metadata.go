package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ffprobeResult mirrors the relevant parts of ffprobe's JSON output.
type ffprobeResult struct {
	Format  ffprobeFormat   `json:"format"`
	Streams []ffprobeStream `json:"streams"`
}

type ffprobeFormat struct {
	Duration string            `json:"duration"`
	Tags     map[string]string `json:"tags"`
}

type ffprobeStream struct {
	CodecType string `json:"codec_type"`
	CodecName string `json:"codec_name"`
	Duration  string `json:"duration"`
}

// BookMetadata holds the author and title extracted from a track's ID3 tags.
type BookMetadata struct {
	Author string
	Title  string
}

// Chapter represents a single chapter (one MP3 file).
type Chapter struct {
	Title    string
	File     string
	Start    float64 // seconds
	End      float64 // seconds
	Duration float64 // seconds
}

// runFFProbe runs ffprobe on file and returns the parsed result.
func runFFProbe(file string) (*ffprobeResult, error) {
	cmd := exec.Command("ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		file,
	)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe on %q: %w", file, err)
	}
	var result ffprobeResult
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, fmt.Errorf("parsing ffprobe output: %w", err)
	}
	return &result, nil
}

// parseDuration converts an ffprobe duration string to float64 seconds.
func parseDuration(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

// tagValue looks up a tag key case-insensitively.
func tagValue(tags map[string]string, keys ...string) string {
	for _, k := range keys {
		for tk, tv := range tags {
			if strings.EqualFold(tk, k) {
				return strings.TrimSpace(tv)
			}
		}
	}
	return ""
}

// getBookMetadata extracts author and title from the first MP3's ID3 tags.
// It prefers album_artist for author and album for the book title.
func getBookMetadata(mp3File string) (*BookMetadata, error) {
	probe, err := runFFProbe(mp3File)
	if err != nil {
		return nil, err
	}

	tags := probe.Format.Tags
	author := tagValue(tags, "album_artist", "artist", "TPE2", "TPE1")
	title := tagValue(tags, "album", "TALB")
	// Fall back to track title if no album tag exists.
	if title == "" {
		title = tagValue(tags, "title", "TIT2")
	}

	return &BookMetadata{Author: author, Title: title}, nil
}

// trackTitle returns the chapter title for a given MP3.
// It uses the "title" ID3 tag, falling back to the filename without extension.
func trackTitle(mp3File string) string {
	probe, err := runFFProbe(mp3File)
	if err == nil && probe.Format.Tags != nil {
		if t := tagValue(probe.Format.Tags, "title", "TIT2"); t != "" {
			return t
		}
	}
	base := filepath.Base(mp3File)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// trackDuration returns the duration of an MP3 in seconds.
func trackDuration(mp3File string) (float64, error) {
	probe, err := runFFProbe(mp3File)
	if err != nil {
		return 0, err
	}
	// Prefer format-level duration; fall back to first audio stream.
	if d := parseDuration(probe.Format.Duration); d > 0 {
		return d, nil
	}
	for _, s := range probe.Streams {
		if s.CodecType == "audio" {
			if d := parseDuration(s.Duration); d > 0 {
				return d, nil
			}
		}
	}
	return 0, fmt.Errorf("could not determine duration of %q", mp3File)
}

// buildChapters creates a Chapter slice (one per MP3) with cumulative start
// times and returns both the slice and the total audiobook duration.
func buildChapters(mp3Files []string) ([]Chapter, float64, error) {
	chapters := make([]Chapter, 0, len(mp3Files))
	var cursor float64

	for _, f := range mp3Files {
		dur, err := trackDuration(f)
		if err != nil {
			return nil, 0, err
		}
		chapters = append(chapters, Chapter{
			Title:    trackTitle(f),
			File:     f,
			Start:    cursor,
			End:      cursor + dur,
			Duration: dur,
		})
		cursor += dur
	}

	return chapters, cursor, nil
}

// extractCoverArt tries to save the embedded cover image from mp3File to
// tmpDir/cover.jpg (or .png).  Returns the path on success, "" on failure.
func extractCoverArt(mp3File, tmpDir string) (string, error) {
	probe, err := runFFProbe(mp3File)
	if err != nil {
		return "", nil
	}

	hasCover := false
	for _, s := range probe.Streams {
		if s.CodecType == "video" {
			hasCover = true
			break
		}
	}
	if !hasCover {
		return "", nil
	}

	coverPath := filepath.Join(tmpDir, "cover.jpg")
	cmd := exec.Command("ffmpeg",
		"-y",
		"-i", mp3File,
		"-an",
		"-vcodec", "copy",
		"-update", "1",
		coverPath,
	)
	// Suppress stderr for this best-effort extraction.
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return "", nil
	}

	info, err := os.Stat(coverPath)
	if err != nil || info.Size() == 0 {
		return "", nil
	}
	return coverPath, nil
}
