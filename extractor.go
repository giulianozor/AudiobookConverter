package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const introFileName = "000.mp3"

// extractMP3sFromZip extracts every .mp3 file from zipPath into tmpDir and
// returns the extracted paths in natural sort order.  When skip000 is true,
// any file whose base name is "000.mp3" (case-insensitive) is skipped.
func extractMP3sFromZip(zipPath, tmpDir string, skip000 bool) ([]string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("opening zip %q: %w", zipPath, err)
	}
	defer r.Close()

	var mp3Paths []string

	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !strings.EqualFold(filepath.Ext(f.Name), ".mp3") {
			continue
		}
		if skip000 && strings.EqualFold(filepath.Base(f.Name), introFileName) {
			continue
		}

		// Build a flat filename from the zip entry path to avoid collisions
		// while still encoding the original relative path.
		flat := strings.NewReplacer("/", "_", "\\", "_").Replace(f.Name)
		destPath := filepath.Join(tmpDir, flat)

		if err := extractZipEntry(f, destPath); err != nil {
			return nil, fmt.Errorf("extracting %s: %w", f.Name, err)
		}

		mp3Paths = append(mp3Paths, destPath)
	}

	// Sort using natural order so "track2" comes before "track10".
	sort.Slice(mp3Paths, func(i, j int) bool {
		return naturalLess(filepath.Base(mp3Paths[i]), filepath.Base(mp3Paths[j]))
	})

	return mp3Paths, nil
}

// extractZipEntry writes the contents of a zip.File to destPath.
func extractZipEntry(f *zip.File, destPath string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, rc)
	return err
}

// naturalLess compares two strings using natural (human) sort order so that
// numeric segments are compared by value rather than lexicographically.
func naturalLess(a, b string) bool {
	for len(a) > 0 && len(b) > 0 {
		ra, rb := rune(a[0]), rune(b[0])

		if unicode.IsDigit(ra) && unicode.IsDigit(rb) {
			// Consume the complete digit run from each string.
			ai := 0
			for ai < len(a) && unicode.IsDigit(rune(a[ai])) {
				ai++
			}
			bi := 0
			for bi < len(b) && unicode.IsDigit(rune(b[bi])) {
				bi++
			}
			na, _ := strconv.Atoi(a[:ai])
			nb, _ := strconv.Atoi(b[:bi])
			if na != nb {
				return na < nb
			}
			a, b = a[ai:], b[bi:]
			continue
		}

		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}
