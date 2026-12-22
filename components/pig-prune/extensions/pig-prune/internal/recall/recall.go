// Package recall finds what a compaction took out of the model's context. PiG keeps every entry in the session file,
// so nothing is stored apart from it: the history is read from the active branch and searched.
package recall

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// Tool is the name of the tool that searches the history, whose own calls and results are never part of it.
const Tool = "recall"

// History is what the latest compaction took out of the context, oldest first.
type History struct{ entries []entry }

// Compacted reads the history from the raw entries of the active branch: everything before the first entry the latest
// compaction kept. A branch without a compaction has an empty history.
func Compacted(branch []json.RawMessage) History {
	records := make([]record, len(branch))
	last := -1

	for i, raw := range branch {
		// A record that does not decode stays empty and is skipped.
		_ = json.Unmarshal(raw, &records[i])

		if records[i].Type == typeCompaction {
			last = i
		}
	}

	if last < 0 {
		return History{}
	}

	end := slices.IndexFunc(records[:last], func(r record) bool { return r.ID == records[last].FirstKeptEntryID })
	if end < 0 {
		end = last
	}

	var h History

	for _, r := range records[:end] {
		if e, ok := r.entry(); ok {
			h.entries = append(h.entries, e)
		}
	}

	return h
}

// Empty reports whether nothing was compacted away.
func (h History) Empty() bool { return len(h.entries) == 0 }

// Search lists the newest entries that hold every word of query, ignoring case, each with its ID and a snippet.
func (h History) Search(query string) string {
	words := strings.Fields(fold(query))

	var (
		hits  []string
		total int
	)

	for _, e := range slices.Backward(h.entries) {
		text := fold(e.text)

		if slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			continue
		}

		total++

		if len(hits) < maxHits {
			hits = append(hits, e.id+" · "+e.kind+" · "+snippet(e.text, text, words))
		}
	}

	if total == 0 {
		return "No match before the last compaction. Try fewer or other words."
	}

	head := plural(total, "match", "matches") + " before the last compaction, newest first"
	if total > len(hits) {
		head += fmt.Sprintf(" (%d shown; add words to narrow)", len(hits))
	}

	return head + ". Call recall with an id to read one in full.\n" + strings.Join(hits, "\n")
}

// ErrUnknownID reports an ID that no compacted entry has.
var ErrUnknownID = errors.New("no compacted entry has this id")

// Read returns the entry id from the character offset on, a page at a time.
func (h History) Read(id string, offset int) (string, error) {
	at := slices.IndexFunc(h.entries, func(e entry) bool { return e.id == id })
	if at < 0 {
		return "", fmt.Errorf("%w: %q", ErrUnknownID, id)
	}

	e := h.entries[at]
	runes := []rune(e.text)
	offset = min(max(offset, 0), len(runes))
	end := min(offset+pageRunes, len(runes))

	out := e.id + " · " + e.kind + " · from before the last compaction: files may have changed since.\n" +
		string(runes[offset:end])
	if end < len(runes) {
		out += fmt.Sprintf("\n[%d more characters: call recall with offset %d]", len(runes)-end, end)
	}

	return out, nil
}

// note tells the model, under a compaction summary, that the detail it lost is still there to read.
const note = "\n\nThe messages this summary replaces are still on record: call " + Tool +
	" with words to search them when you need an exact detail, decision, error or output the summary leaves out."

// Annotate adds the note to the compaction summaries of a request's messages, leaving the given ones untouched. ok is
// false when there is none. The note is the same in every request, so it costs no prompt-cache rebuild of its own.
func Annotate(messages []any) (out []any, ok bool) {
	for i, raw := range messages {
		m, _ := raw.(map[string]any)

		summary, _ := m["summary"].(string)
		if m["role"] != "compactionSummary" || strings.HasSuffix(summary, note) {
			continue
		}

		if !ok {
			out, ok = slices.Clone(messages), true
		}

		m = maps.Clone(m)
		m["summary"] = summary + note
		out[i] = m
	}

	return out, ok
}

const (
	typeCompaction = "compaction"
	maxHits        = 8
	pageRunes      = 6000
	snippetBefore  = 60
	snippetRunes   = 200
)

// record is the part of a session entry that the history reads.
type record struct {
	ID               string  `json:"id"`
	Type             string  `json:"type"`
	FirstKeptEntryID string  `json:"firstKeptEntryId"`
	CustomType       string  `json:"customType"`
	Content          any     `json:"content"`
	Message          message `json:"message"`
}

type message struct {
	Role               string `json:"role"`
	ToolName           string `json:"toolName"`
	Content            any    `json:"content"`
	Command            string `json:"command"`
	Output             string `json:"output"`
	ExcludeFromContext bool   `json:"excludeFromContext"`
}

type entry struct{ id, kind, text string }

// entry is the record as searchable text; ok is false for what the model never saw, its thinking and recall itself.
func (r record) entry() (entry, bool) {
	e := entry{id: r.ID}

	switch {
	case r.Type == "custom_message":
		e.kind, e.text = r.CustomType, textOf(r.Content)
	case r.Type != "message":
	case r.Message.Role == "bashExecution":
		if !r.Message.ExcludeFromContext { // "!!" keeps a command from the model
			e.kind, e.text = "user command", "$ "+r.Message.Command+"\n"+r.Message.Output
		}
	case r.Message.Role == "toolResult":
		if r.Message.ToolName != Tool {
			e.kind, e.text = "result of "+r.Message.ToolName, textOf(r.Message.Content)
		}
	default:
		e.kind, e.text = r.Message.Role, textOf(r.Message.Content)
	}

	return e, strings.TrimSpace(e.text) != ""
}

// textOf joins the text and the tool calls of a message's content.
func textOf(content any) string {
	if s, ok := content.(string); ok {
		return s
	}

	blocks, _ := content.([]any)

	var parts []string

	for _, raw := range blocks {
		b, _ := raw.(map[string]any)

		switch name, _ := b["name"].(string); {
		case b["type"] == "text":
			text, _ := b["text"].(string)
			parts = append(parts, text)
		case b["type"] == "toolCall" && name != Tool:
			args, err := json.Marshal(b["arguments"])
			if err == nil {
				parts = append(parts, "call "+name+" "+string(args))
			}
		default:
		}
	}

	return strings.Join(parts, "\n")
}

// fold lowers text one rune for one rune, so positions in it match positions in the original.
func fold(text string) string { return strings.Map(unicode.ToLower, text) }

// snippet is one line of text around the first word found.
func snippet(text, folded string, words []string) string {
	start := 0

	if len(words) > 0 {
		before, _, _ := strings.Cut(folded, words[0])
		start = max(len([]rune(before))-snippetBefore, 0)
	}

	runes := []rune(text)
	end := min(start+snippetRunes, len(runes))
	out := strings.Join(strings.Fields(string(runes[start:end])), " ")

	if start > 0 {
		out = "…" + out
	}

	if end < len(runes) {
		out += "…"
	}

	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return fmt.Sprintf("%d %s", n, many)
}
