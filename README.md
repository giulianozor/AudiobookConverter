# AudiobookConverter

A command-line Go tool that converts a ZIP archive of MP3 files into a single
M4B audiobook file with embedded chapters, cover art, and author/title metadata.

## Requirements

* **Go 1.24+** to build
* **FFmpeg** (including `ffprobe`) installed and available on `$PATH`

## Installation

```bash
git clone https://github.com/giulianozor/AudiobookConverter.git
cd AudiobookConverter
go build -o audiobookconverter .
```

## Usage

```
audiobookconverter -input <file.zip> [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-input` | *(required)* | Path to the ZIP file containing MP3s |
| `-bitrate` | `128k` | Output AAC bitrate (e.g. `64k`, `128k`, `256k`) |
| `-output` | `.` | Base output directory |

### Example

```bash
audiobookconverter -input "my_audiobook.zip" -bitrate 64k -output ~/Audiobooks
```

The tool will:

1. Extract all `.mp3` files from the ZIP in natural sort order.
2. Read book metadata (author, title, cover art) from the first MP3's ID3 tags.
3. Build one chapter per MP3 (using each track's `title` tag or filename).
4. Encode everything to AAC at the specified bitrate and mux into an M4B container.
5. Save the result to `<output>/<author>/<title>.m4b`.

### Progress output

While converting the tool prints a live progress line:

```
Ch 3/15 "The First Battle"        | Pos: 01:23:45/12:34:56 (11.1%) | Speed: 2.50x | Elapsed: 00:05:30 | ETA: 00:44:10
```

* **Ch** – current chapter / total chapters
* **Pos** – current audio position / total length (percentage)
* **Speed** – conversion speed relative to realtime
* **Elapsed** – wall-clock time since conversion started
* **ETA** – estimated time remaining

## Output structure

```
<output>/
└── <Author Name>/
    └── <Book Title>.m4b
```

Characters that are invalid in file/directory names (`/ \ : * ? " < > |`) are
replaced with underscores.
