// Package sessions reads PiG's session files for the session list.
package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	day  = 24 * time.Hour
	week = 7 * day
)

// Age is "now", minutes, hours, days or weeks ago.
func Age(now, t time.Time) string {
	d := now.Sub(t)

	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < day:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	case d < 2*week:
		return fmt.Sprintf("%dd", int(d/day))
	default:
		return fmt.Sprintf("%dw", int(d/week))
	}
}

// Row is one session in the list.
type Row struct {
	// Path is the session's JSONL file.
	Path string
	// ID is the session id from the file header, "" for a session with no file yet.
	ID string
	// Cwd is the folder the session ran in.
	Cwd string
	// Title is the session's name, else the first line of its first user message, else "(empty session)".
	Title string
	// Modified is the last entry's time, else the header's, else the file's.
	Modified time.Time
	// Current reports that the row is the session the frontend shows.
	Current bool
}

// Reader lists sessions and caches each file's summary by path, size and mtime.
type Reader struct {
	cache map[string]cached
}

// List returns the sessions of dir ordered newest modified first, ties by file basename descending.
func (r *Reader) List(dir, currentPath, currentName string, now time.Time) []Row {
	if r.cache == nil {
		r.cache = map[string]cached{}
	}

	rows, seen := r.scan(dir)
	rows = markCurrent(rows, currentPath)

	for path := range r.cache {
		if !seen[path] {
			delete(r.cache, path)
		}
	}

	sortRows(rows)

	if currentPath == "" || slices.ContainsFunc(rows, func(row Row) bool { return row.Path == currentPath }) {
		return rows
	}

	current := Row{Path: currentPath, Title: titleOf(currentName, ""), Modified: now, Current: true}

	return append([]Row{current}, rows...)
}

// sortRows puts the newest modified first, ties by file basename descending.
func sortRows(rows []Row) {
	slices.SortStableFunc(rows, func(a, b Row) int {
		if c := b.Modified.Compare(a.Modified); c != 0 {
			return c
		}

		return strings.Compare(filepath.Base(b.Path), filepath.Base(a.Path))
	})
}

// cached is one file's summary and the stat key it was read at.
type cached struct {
	size     int64
	modTime  time.Time
	summary  summary
	complete bool
}

// summary is the parts of a session file the list shows.
type summary struct {
	id       string
	cwd      string
	title    string
	modified time.Time
}

const emptyTitle = "(empty session)"

// scan reads the directory's session files, reusing cached summaries whose size and mtime did not change.
func (r *Reader) scan(dir string) (rows []Row, seen map[string]bool) {
	seen = map[string]bool{}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, seen
	}

	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}

		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		seen[path] = true

		c := r.cache[path]
		if c.size != info.Size() || !c.modTime.Equal(info.ModTime()) {
			s, ok := readSummary(path, info.ModTime())
			c = cached{size: info.Size(), modTime: info.ModTime(), summary: s, complete: ok}
			r.cache[path] = c
		}

		if !c.complete {
			continue
		}

		rows = append(rows, Row{
			Path: path, ID: c.summary.id, Cwd: c.summary.cwd, Title: c.summary.title, Modified: c.summary.modified,
			Current: false,
		})
	}

	return rows, seen
}

// markCurrent marks the existing current session's row, if any.
func markCurrent(rows []Row, currentPath string) []Row {
	if currentPath == "" {
		return rows
	}

	for i := range rows {
		if rows[i].Path == currentPath {
			rows[i].Current = true
		}
	}

	return rows
}

// readSummary summarizes the session file at path, ok false when it is unreadable or has no session header.
func readSummary(path string, mtime time.Time) (summary, bool) {
	f, err := os.Open(path) //nolint:gosec // the session file the directory lists
	if err != nil {
		return summary{}, false
	}
	defer func() { _ = f.Close() }()

	r := bufio.NewReader(f)

	line, err := r.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return summary{}, false
	}

	header, ok := parseHeader(line)
	if !ok {
		return summary{}, false
	}

	last, headerTime := time.Time{}, time.Time{}
	if t, parsed := parseTimestamp(header["timestamp"]); parsed {
		headerTime = t
	}

	p := parsed{}
	if !readEntries(r, &p) {
		return summary{}, false
	}

	if !p.last.IsZero() {
		last = p.last
	}

	modified := mtime
	if !headerTime.IsZero() {
		modified = headerTime
	}

	if !last.IsZero() {
		modified = last
	}

	id, _ := jsonString(header["id"])
	cwd, _ := jsonString(header["cwd"])

	return summary{id: id, cwd: cwd, title: titleOf(p.name, p.first), modified: modified}, true
}

// parsed is what the entries of one session file add to its header.
type parsed struct {
	name      string
	first     string
	haveFirst bool
	last      time.Time
}

// readEntries folds every entry line into p and reports whether the file was read to the end.
func readEntries(r *bufio.Reader, p *parsed) bool {
	for {
		line, err := r.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			applyLine(trimmed, p)
		}

		if errors.Is(err, io.EOF) {
			return true
		}

		if err != nil {
			return false
		}
	}
}

// applyLine folds one JSON entry line into p, skipping a line that is not a JSON object.
func applyLine(line []byte, p *parsed) {
	var entry map[string]json.RawMessage
	if json.Unmarshal(line, &entry) != nil {
		return
	}

	if t, ok := parseTimestamp(entry["timestamp"]); ok {
		p.last = t
	}

	applyEntry(entry, p)
}

// parseHeader decodes the session header line, requiring its type to be "session".
func parseHeader(line []byte) (map[string]json.RawMessage, bool) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return nil, false
	}

	var header map[string]json.RawMessage
	if json.Unmarshal(trimmed, &header) != nil {
		return nil, false
	}

	typ, _ := jsonString(header["type"])

	return header, typ == "session"
}

// applyEntry folds one session entry into the latest session_info name and the first user message text.
func applyEntry(entry map[string]json.RawMessage, p *parsed) {
	typ, _ := jsonString(entry["type"])

	switch typ {
	case "session_info":
		if n, ok := jsonString(entry["name"]); ok {
			p.name = strings.TrimSpace(n)
		}
	case "message":
		if p.haveFirst {
			return
		}

		text, ok := userText(entry["message"])
		if ok && text != "" {
			p.first, p.haveFirst = text, true
		}
	default:
	}
}

// userText is the text of a user message: a string content, or the concatenated text blocks of an array.
func userText(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}

	var message struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}

	if json.Unmarshal(raw, &message) != nil || message.Role != "user" {
		return "", false
	}

	if text, ok := jsonString(message.Content); ok {
		return text, true
	}

	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}

	if json.Unmarshal(message.Content, &blocks) != nil {
		return "", false
	}

	var b strings.Builder

	for _, block := range blocks {
		if block.Type == "text" {
			_, _ = b.WriteString(block.Text) // a strings.Builder never fails
		}
	}

	return b.String(), true
}

// jsonString decodes raw as a JSON string, ok false when absent, null or another type.
func jsonString(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}

	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}

	return s, true
}

// parseTimestamp parses an RFC3339 timestamp field.
func parseTimestamp(raw json.RawMessage) (time.Time, bool) {
	s, ok := jsonString(raw)
	if !ok || s == "" {
		return time.Time{}, false
	}

	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, false
	}

	return t, true
}

// titleOf is the name, else the first line of the first user message, else "(empty session)".
func titleOf(name, first string) string {
	title := strings.TrimSpace(name)
	if title == "" {
		line, _, _ := strings.Cut(strings.TrimSpace(first), "\n")
		title = strings.TrimSpace(line)
	}

	if title == "" {
		return emptyTitle
	}

	return title
}
