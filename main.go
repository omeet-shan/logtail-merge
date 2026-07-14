// Command logtail merges timestamped log lines from several files.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("logtail", flag.ContinueOnError)
	fs.SetOutput(stderr)
	follow := fs.Bool("follow", false, "watch files and print lines as they arrive")
	interval := fs.Duration("interval", 250*time.Millisecond, "poll interval used with --follow")
	maxLines := fs.Int("max-lines", 0, "stop after this many lines, 0 means no limit")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: logtail [flags] <file> [file...]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	paths := fs.Args()
	if len(paths) == 0 {
		fs.Usage()
		return exitUsage
	}
	if *interval <= 0 {
		fmt.Fprintln(stderr, "logtail: interval must be positive")
		return exitUsage
	}
	entries, skipped, err := CollectPaths(paths)
	if err != nil {
		fmt.Fprintf(stderr, "logtail: %v\n", err)
		return exitFail
	}
	merged := Merge(entries)
	if *maxLines > 0 && len(merged) > *maxLines {
		merged = merged[:*maxLines]
	}
	for _, entry := range merged {
		writeEntry(stdout, entry)
	}
	if skipped > 0 {
		fmt.Fprintf(stderr, "logtail: skipped %d line(s) without a timestamp\n", skipped)
	}
	if !*follow {
		return exitOK
	}
	return followPaths(paths, stdout, stderr, *interval, *maxLines)
}

func writeEntry(w io.Writer, entry Entry) {
	fmt.Fprintf(w, "%s %s %s\n", entry.Time.Format(time.RFC3339Nano), entry.Source, entry.Line)
}
