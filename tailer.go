package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

// layouts are the timestamp formats recognised at the head of a log line.
var layouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05",
	"02/Jan/2006:15:04:05 -0700",
}

// ErrNoTimestamp reports a line whose prefix is not a known timestamp.
var ErrNoTimestamp = errors.New("no timestamp prefix")

// Entry is one log line together with the file it came from.
type Entry struct {
	Time   time.Time
	Source string
	Line   string
}

// ParseEntry splits raw into a timestamp, a source name and the payload.
func ParseEntry(source, raw string) (Entry, error) {
	line := strings.TrimRight(raw, "\r\n")
	if strings.TrimSpace(line) == "" {
		return Entry{}, ErrNoTimestamp
	}
	for i := 0; i < len(line); i++ {
		if line[i] != ' ' {
			continue
		}
		ts, ok := parseStamp(line[:i])
		if !ok {
			continue
		}
		return Entry{Time: ts, Source: source, Line: strings.TrimSpace(line[i+1:])}, nil
	}
	return Entry{}, fmt.Errorf("%s: %w", source, ErrNoTimestamp)
}

func parseStamp(value string) (time.Time, bool) {
	for _, layout := range layouts {
		if ts, err := time.Parse(layout, value); err == nil {
			return ts, true
		}
	}
	return time.Time{}, false
}

// Source pairs a reader with the name used in the merged output.
type Source struct {
	Name   string
	Reader io.Reader
}

// Collect parses every line from src and counts the lines it could not parse.
func Collect(src Source) ([]Entry, int, error) {
	scanner := bufio.NewScanner(src.Reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	entries := make([]Entry, 0, 64)
	skipped := 0
	for scanner.Scan() {
		entry, err := ParseEntry(src.Name, scanner.Text())
		if err != nil {
			skipped++
			continue
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, skipped, err
	}
	return entries, skipped, nil
}

// CollectPaths opens each path in argument order and returns merged entries.
func CollectPaths(paths []string) ([]Entry, int, error) {
	all := make([]Entry, 0, 128)
	skipped := 0
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			return nil, skipped, err
		}
		entries, bad, err := Collect(Source{Name: path, Reader: file})
		file.Close()
		if err != nil {
			return nil, skipped, err
		}
		all = append(all, entries...)
		skipped += bad
	}
	return all, skipped, nil
}

// Merge returns a copy sorted by timestamp, keeping input order on ties.
func Merge(entries []Entry) []Entry {
	out := make([]Entry, len(entries))
	copy(out, entries)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Time.Before(out[j].Time)
	})
	return out
}

// Tailer follows a single file, returning complete lines as they appear.
type Tailer struct {
	path   string
	offset int64
	buf    []byte
}

// NewTailer positions the tailer at the current end of path.
func NewTailer(path string) (*Tailer, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	return &Tailer{path: path, offset: info.Size()}, nil
}

// Path reports the file the tailer watches.
func (t *Tailer) Path() string {
	return t.path
}

// Poll reads bytes appended since the previous call and returns whole lines.
func (t *Tailer) Poll() ([]string, error) {
	file, err := os.Open(t.path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if _, err := file.Seek(t.offset, io.SeekStart); err != nil {
		return nil, err
	}
	chunk, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	t.offset += int64(len(chunk))
	t.buf = append(t.buf, chunk...)
	lines := make([]string, 0, 8)
	for {
		idx := bytes.IndexByte(t.buf, '\n')
		if idx < 0 {
			break
		}
		lines = append(lines, string(t.buf[:idx]))
		t.buf = t.buf[idx+1:]
	}
	return lines, nil
}

// followPaths streams appended lines from every path until maxLines is hit.
func followPaths(paths []string, stdout, stderr io.Writer, interval time.Duration, maxLines int) int {
	tailers := make([]*Tailer, 0, len(paths))
	for _, path := range paths {
		tailer, err := NewTailer(path)
		if err != nil {
			fmt.Fprintf(stderr, "logtail: %v\n", err)
			return exitFail
		}
		tailers = append(tailers, tailer)
	}
	printed := 0
	for {
		batch := make([]Entry, 0, 16)
		for _, tailer := range tailers {
			lines, err := tailer.Poll()
			if err != nil {
				fmt.Fprintf(stderr, "logtail: %v\n", err)
				return exitFail
			}
			for _, line := range lines {
				if entry, perr := ParseEntry(tailer.Path(), line); perr == nil {
					batch = append(batch, entry)
				}
			}
		}
		for _, entry := range Merge(batch) {
			if maxLines > 0 && printed >= maxLines {
				return exitOK
			}
			writeEntry(stdout, entry)
			printed++
		}
		time.Sleep(interval)
	}
}
