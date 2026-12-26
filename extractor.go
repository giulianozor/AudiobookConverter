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

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode"
)

const (
	introFileName = "000.mp3"
	cilpSuffix    = "_cilp.mp3"
)

// shouldSkipMP3 reports whether the file with the given base name should be
// ignored. When skip000 is true, both "000.mp3" and files matching
// "*_CILP.mp3" (case-insensitive) are skipped.
func shouldSkipMP3(base string, skip000 bool) bool {
	if !skip000 {
		return false
	}
	lower := strings.ToLower(base)
	return lower == introFileName || strings.HasSuffix(lower, cilpSuffix)
}

// extractMP3sFromZip extracts every .mp3 file from zipPath into tmpDir and
// returns the extracted paths in natural sort order.  When skip000 is true,
// any file whose base name is "000.mp3" or matches "*_CILP.mp3"
// (case-insensitive) is skipped.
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
		if shouldSkipMP3(filepath.Base(f.Name), skip000) {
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

// extractMP3sFrom7z extracts every .mp3 file from a 7z archive into tmpDir
// and returns the extracted paths in natural sort order.
func extractMP3sFrom7z(archivePath, tmpDir string, skip000 bool) ([]string, error) {
	r, err := sevenzip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("opening 7z %q: %w", archivePath, err)
	}
	defer r.Close()

	var mp3Paths []string

	for _, f := range r.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		if !strings.EqualFold(filepath.Ext(f.Name), ".mp3") {
			continue
		}
		if shouldSkipMP3(filepath.Base(f.Name), skip000) {
			continue
		}

		flat := strings.NewReplacer("/", "_", "\\", "_").Replace(f.Name)
		destPath := filepath.Join(tmpDir, flat)

		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("opening entry %s: %w", f.Name, err)
		}

		out, err := os.Create(destPath)
		if err != nil {
			rc.Close()
			return nil, fmt.Errorf("creating %s: %w", destPath, err)
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		if err := out.Close(); err != nil {
			return nil, fmt.Errorf("closing %s: %w", destPath, err)
		}
		if copyErr != nil {
			return nil, fmt.Errorf("extracting %s: %w", f.Name, copyErr)
		}

		mp3Paths = append(mp3Paths, destPath)
	}

	sort.Slice(mp3Paths, func(i, j int) bool {
		return naturalLess(filepath.Base(mp3Paths[i]), filepath.Base(mp3Paths[j]))
	})

	return mp3Paths, nil
}

// extractMP3sFromRar extracts every .mp3 file from a RAR archive into tmpDir
// and returns the extracted paths in natural sort order.
func extractMP3sFromRar(archivePath, tmpDir string, skip000 bool) ([]string, error) {
	r, err := rardecode.OpenReader(archivePath, "")
	if err != nil {
		return nil, fmt.Errorf("opening rar %q: %w", archivePath, err)
	}
	defer r.Close()

	var mp3Paths []string

	for {
		hdr, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading rar entry: %w", err)
		}
		if hdr.IsDir {
			continue
		}
		if !strings.EqualFold(filepath.Ext(hdr.Name), ".mp3") {
			continue
		}
		if shouldSkipMP3(filepath.Base(hdr.Name), skip000) {
			continue
		}

		flat := strings.NewReplacer("/", "_", "\\", "_").Replace(hdr.Name)
		destPath := filepath.Join(tmpDir, flat)

		out, err := os.Create(destPath)
		if err != nil {
			return nil, fmt.Errorf("creating %s: %w", destPath, err)
		}
		_, copyErr := io.Copy(out, r)
		if err := out.Close(); err != nil {
			return nil, fmt.Errorf("closing %s: %w", destPath, err)
		}
		if copyErr != nil {
			return nil, fmt.Errorf("extracting %s: %w", hdr.Name, copyErr)
		}

		mp3Paths = append(mp3Paths, destPath)
	}

	sort.Slice(mp3Paths, func(i, j int) bool {
		return naturalLess(filepath.Base(mp3Paths[i]), filepath.Base(mp3Paths[j]))
	})

	return mp3Paths, nil
}

// collectMP3sFromDir walks dirPath, collects all .mp3 files in natural sort
// order, and returns their absolute paths. When skip000 is true, any file
// whose base name is "000.mp3" or matches "*_CILP.mp3" (case-insensitive)
// is skipped.
func collectMP3sFromDir(dirPath string, skip000 bool) ([]string, error) {
	var mp3Paths []string

	err := filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".mp3") {
			return nil
		}
		if shouldSkipMP3(filepath.Base(path), skip000) {
			return nil
		}
		mp3Paths = append(mp3Paths, path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking directory %q: %w", dirPath, err)
	}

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
	_, copyErr := io.Copy(out, rc)
	if err := out.Close(); err != nil {
		return err
	}
	return copyErr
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
