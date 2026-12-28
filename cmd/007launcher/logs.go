//go:build windows

package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	logEntryMax = 2000
	logReadMax  = 8 << 20
)

var (
	ansi     = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	logEntry = regexp.MustCompile(`^\[(\d\d:\d\d:\d\d)[.\d]*\] \[(DEBUG|INFO|WARN|ERROR)\] (.*)$`)
	slogLine = regexp.MustCompile(`^\d{4}/\d\d/\d\d (\d\d:\d\d:\d\d) (DEBUG|INFO|WARN|ERROR) (.*)$`)
)

type logLine struct {
	Time  string `json:"time"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

type logTail struct {
	File    string    `json:"file"`
	Size    int64     `json:"size"`
	Entries []logLine `json:"entries"`
}

// newestLog returns the most recently written non-empty log file.
func newestLog(dir string) string {
	files, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	best := ""
	var bestTime time.Time
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil && fi.Size() > 0 && !fi.ModTime().Before(bestTime) {
			best, bestTime = f, fi.ModTime()
		}
	}
	return best
}

// parseLog splits server output into entries. Lines without a header (request
// dumps, SQL locations) belong to the entry above them.
func parseLog(b []byte, levels map[string]bool, limit int) []logLine {
	out := []logLine{}
	var cur *logLine
	flush := func() {
		if cur != nil && levels[cur.Level] {
			cur.Text = strings.TrimSpace(cur.Text)
			out = append(out, *cur)
		}
	}
	for line := range strings.Lines(string(b)) {
		if len(line) > logEntryMax {
			line = line[:logEntryMax] + " …"
		}
		line = strings.TrimRight(ansi.ReplaceAllString(strings.ToValidUTF8(line, "·"), ""), "\r\n")
		m := logEntry.FindStringSubmatch(line)
		if m == nil {
			m = slogLine.FindStringSubmatch(line)
		}
		if m != nil {
			flush()
			cur = &logLine{Time: m[1], Level: m[2], Text: m[3]}
		} else if cur != nil && len(cur.Text) < logEntryMax {
			cur.Text += "\n" + line
		}
	}
	flush()
	return out[max(0, len(out)-limit):]
}

// tailLog reads the last entries of a log, widening the window until there are
// enough of them: response bodies make some logs very sparse.
func tailLog(path string, levels map[string]bool, limit int) (logTail, error) {
	t := logTail{File: filepath.Base(path), Entries: []logLine{}}
	f, err := os.Open(path)
	if err != nil {
		return t, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return t, err
	}
	t.Size = fi.Size()
	for window := int64(512 << 10); ; window *= 4 {
		n := min(window, logReadMax, t.Size)
		b := make([]byte, n)
		if _, err := f.ReadAt(b, t.Size-n); err != nil && err != io.EOF {
			return t, err
		}
		t.Entries = parseLog(b, levels, limit)
		if len(t.Entries) >= limit || n == t.Size || n == logReadMax {
			return t, nil
		}
	}
}
