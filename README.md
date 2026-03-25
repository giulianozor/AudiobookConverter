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

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `-input` | `-i` | *(required)* | Path to the ZIP file containing MP3s |
| `-bitrate` | `-b` | `128k` | Output AAC bitrate (e.g. `64k`, `128k`, `256k`) |
| `-output` | `-o` | `.` | Base output directory |
| `-author` | `-a` | *(from tags)* | Override the author name from ID3 metadata |
| `-title` | `-t` | *(from tags)* | Override the book title from ID3 metadata |
| `-skip000` | `-s` | `true` | Skip `000.mp3` if present in the archive |
| `-verbose` | `-v` | `false` | Print concat list, metadata and ffmpeg command; ask for confirmation |

### Example

```bash
audiobookconverter -i "my_audiobook.zip" -b 64k -o ~/Audiobooks
audiobookconverter -input "my_audiobook.zip" -bitrate 64k -output ~/Audiobooks -author "Jane Doe" -title "My Book"
```

The tool will:

1. Extract all `.mp3` files from the ZIP in natural sort order.
2. Read book metadata (author, title, cover art) from the first MP3's ID3 tags.
3. Build one chapter per MP3 (using each track's `title` tag or filename).
4. Encode everything to AAC at the specified bitrate and mux into an M4B container.
5. Save the result to `<output>/<author>/<title>/<title>.m4b`.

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
    └── <Book Title>/
        └── <Book Title>.m4b
```

Characters that are invalid in file/directory names (`/ \ : * ? " < > |`) are
replaced with underscores.
