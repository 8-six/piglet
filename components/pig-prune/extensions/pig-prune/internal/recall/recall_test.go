package recall

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func branch(entries ...string) []json.RawMessage {
	out := make([]json.RawMessage, len(entries))
	for i, e := range entries {
		out[i] = json.RawMessage(e)
	}

	return out
}

func said(id, text string) string {
	return fmt.Sprintf(`{"type":"message","id":%q,"message":{"role":"user","content":[{"type":"text","text":%q}]}}`,
		id, text)
}

const compaction = `{"type":"compaction","id":"c","summary":"s","firstKeptEntryId":"kept"}`

func TestHistory_HoldsOnlyWhatACompactionDropped(t *testing.T) {
	entries := []string{
		said("old", "Use PORT 4173, never 3000"),
		said("kept", "port again"),
	}

	if h := Compacted(branch(entries...)); !h.Empty() {
		t.Fatalf("nothing was compacted: %+v", h)
	}

	got := Compacted(branch(append(entries, compaction)...)).Search("port 4173")
	if !strings.Contains(got, "1 match ") || !strings.Contains(got, "old · user · Use PORT 4173") {
		t.Fatalf("search = %q", got)
	}

	if got := Compacted(branch(append(entries, compaction)...)).Search("again"); !strings.HasPrefix(got, "No match") {
		t.Fatalf("a kept entry is still in context: %q", got)
	}
}

func TestHistory_LeavesOutWhatTheModelMustNotSee(t *testing.T) {
	h := Compacted(branch(
		`{"type":"message","id":"a","message":{"role":"assistant","content":[`+
			`{"type":"thinking","thinking":"secretly"},{"type":"toolCall","name":"bash","arguments":{"command":"make"}},`+
			`{"type":"toolCall","name":"recall","arguments":{"query":"needle"}}]}}`,
		`{"type":"message","id":"r","message":{"role":"toolResult","toolName":"recall","content":[`+
			`{"type":"text","text":"needle"}]}}`,
		`{"type":"message","id":"x","message":{"role":"bashExecution","command":"cat","output":"needle",`+
			`"excludeFromContext":true}}`,
		`{"type":"message","id":"b","message":{"role":"bashExecution","command":"ls","output":"go.mod"}}`,
		`{"type":"custom_message","id":"m","customType":"pig-background","content":"job finished"}`,
		said("kept", "next"),
		compaction,
	))

	for _, gone := range []string{"secretly", "needle"} {
		if got := h.Search(gone); !strings.HasPrefix(got, "No match") {
			t.Errorf("%s = %q", gone, got)
		}
	}

	found := map[string]string{"make": "a · assistant", "go.mod": "b · user command", "finished": "m · pig-"}
	for word, id := range found {
		if got := h.Search(word); !strings.Contains(got, id) {
			t.Errorf("%s = %q", word, got)
		}
	}
}

func TestSearch_ShowsTheNewestAndReadPages(t *testing.T) {
	entries := make([]string, 0, maxHits)
	for i := range maxHits + 2 {
		entries = append(entries, said(fmt.Sprintf("e%d", i), "Ünïcode needle"))
	}

	long := strings.Repeat("é", pageRunes) + "tail"
	entries = append(entries, said("long", long), said("kept", "x"), compaction)
	h := Compacted(branch(entries...))

	got := h.Search("ünïcode NEEDLE")
	if !strings.Contains(got, "10 matches") || !strings.Contains(got, "(8 shown") || strings.Contains(got, "\ne1 ·") {
		t.Fatalf("search = %q", got)
	}

	page, err := h.Read("long", 0)
	if err != nil || !strings.HasSuffix(page, fmt.Sprintf("[4 more characters: call recall with offset %d]", pageRunes)) {
		t.Fatalf("page = %q, %v", page[len(page)-80:], err)
	}

	rest, err := h.Read("long", pageRunes)
	if err != nil || !strings.HasSuffix(rest, "\ntail") {
		t.Fatalf("rest = %q, %v", rest, err)
	}

	_, err = h.Read("kept", 0)
	if !errors.Is(err, ErrUnknownID) {
		t.Fatalf("a kept entry reads: %v", err)
	}
}

func TestAnnotate_MarksSummariesOnce(t *testing.T) {
	messages := []any{
		map[string]any{"role": "compactionSummary", "summary": "s"},
		map[string]any{"role": "user", "content": "hi"},
	}

	out, ok := Annotate(messages)
	first, _ := out[0].(map[string]any)
	original, _ := messages[0].(map[string]any)

	if !ok || first["summary"] != "s"+note || original["summary"] != "s" {
		t.Fatalf("annotate = %v, %v", out, ok)
	}

	if _, again := Annotate(out); again {
		t.Fatal("annotated twice")
	}
}
