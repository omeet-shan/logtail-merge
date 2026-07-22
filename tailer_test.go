package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseEntryRFC3339(t *testing.T) {
	entry, err := ParseEntry("a.log", "2024-05-11T09:14:02Z GET /healthz 200")
	if err != nil {
		t.Fatalf("ParseEntry: %v", err)
	}
	if entry.Source != "a.log" {
		t.Fatalf("source = %q", entry.Source)
	}
	if entry.Line != "GET /healthz 200" {
		t.Fatalf("line = %q", entry.Line)
	}
	want := time.Date(2024, 5, 11, 9, 14, 2, 0, time.UTC)
	if !entry.Time.Equal(want) {
		t.Fatalf("time = %s, want %s", entry.Time, want)
	}
}

func TestParseEntryNginxFormat(t *testing.T) {
	raw := "10/Oct/2000:13:55:36 -0700 GET /apache_pb.gif 200"
	entry, err := ParseEntry("access.log", raw)
	if err != nil {
		t.Fatalf("ParseEntry: %v", err)
	}
	if entry.Line != "GET /apache_pb.gif 200" {
		t.Fatalf("line = %q", entry.Line)
	}
	if entry.Time.IsZero() {
		t.Fatal("timestamp was not parsed")
	}
}

func TestParseEntryRejectsPlainText(t *testing.T) {
	if _, err := ParseEntry("a.log", "worker started"); err == nil {
		t.Fatal("expected an error for a line without a timestamp")
	}
}

func TestMergeOrdersByTimestamp(t *testing.T) {
	base := time.Date(2024, 5, 11, 9, 0, 0, 0, time.UTC)
	entries := []Entry{
		{Time: base.Add(2 * time.Second), Source: "b.log", Line: "third"},
		{Time: base, Source: "a.log", Line: "first"},
		{Time: base.Add(time.Second), Source: "b.log", Line: "second"},
	}
	merged := Merge(entries)
	want := []string{"first", "second", "third"}
	for i, line := range want {
		if merged[i].Line != line {
			t.Fatalf("position %d = %q, want %q", i, merged[i].Line, line)
		}
	}
	if entries[0].Line != "third" {
		t.Fatal("Merge modified the input slice")
	}
}

func TestCollectSkipsUnparsableLines(t *testing.T) {
	body := strings.Join([]string{
		"2024-05-11T09:00:00Z first",
		"no timestamp here",
		"2024-05-11T09:00:01Z second",
	}, "\n")
	entries, skipped, err := Collect(Source{Name: "a.log", Reader: strings.NewReader(body)})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(entries) != 2 || skipped != 1 {
		t.Fatalf("entries = %d, skipped = %d", len(entries), skipped)
	}
}

func TestTailerReadsAppendedLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "access.log")
	if err := os.WriteFile(path, []byte("old line\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	tailer, err := NewTailer(path)
	if err != nil {
		t.Fatalf("NewTailer: %v", err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := file.WriteString("new line\npartial"); err != nil {
		t.Fatalf("append: %v", err)
	}
	file.Close()
	lines, err := tailer.Poll()
	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if len(lines) != 1 || lines[0] != "new line" {
		t.Fatalf("lines = %v", lines)
	}
}
