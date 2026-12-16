package frontend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func writeSessionFixture(t *testing.T, dir, file, id, name string, modified time.Time) {
	t.Helper()

	header, err := json.Marshal(map[string]any{
		"type": "session", "version": 3, "id": id, "cwd": "/work",
		"timestamp": modified.Add(-time.Hour).Format(time.RFC3339),
	})
	if err != nil {
		t.Fatal(err)
	}

	info, err := json.Marshal(map[string]any{
		"type": "session_info", "id": "n", "timestamp": modified.Format(time.RFC3339), "name": name,
	})
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, file)

	err = os.MkdirAll(dir, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, append(append(header, '\n'), append(info, '\n')...), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

// requireText fails when text lacks one of wants.
func requireText(t *testing.T, text string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}

// requireSessionEntries checks the fixture list's New session row, current empty session and two files.
func requireSessionEntries(t *testing.T, entries []sessionEntry) {
	t.Helper()

	want := []struct {
		title, id string
		current   bool
	}{
		{"New session", "", false},
		{style.StatusDot + " Working", "", true},
		{"Alpha plan", "alpha-id", false},
		{"Beta fix", "beta-id", false},
	}

	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %d", entries, len(want))
	}

	for i, w := range want {
		e := entries[i]
		if e.title != w.title || e.id != w.id || e.current != w.current {
			t.Errorf("entry %d = %+v, want title %q id %q current %v", i, e, w.title, w.id, w.current)
		}
	}

	if entries[1].age != "now" || entries[2].age != "5m" || entries[3].age != "2h" {
		t.Errorf("ages = %q, %q, %q; want now, 5m, 2h", entries[1].age, entries[2].age, entries[3].age)
	}
}

// fixtureList is the session list of a fresh workspace with two sessions on disk.
func fixtureList(t *testing.T) *session {
	t.Helper()

	dir := t.TempDir()
	now := time.Now()
	writeSessionFixture(t, dir, "alpha.jsonl", "alpha-id", "Alpha plan", now.Add(-5*time.Minute-30*time.Second))
	writeSessionFixture(t, dir, "beta.jsonl", "beta-id", "Beta fix", now.Add(-2*time.Hour-30*time.Second))

	s := &session{columns: 140, rows: 40}
	s.live.sessionFile = filepath.Join(dir, "current.jsonl")
	s.foot = fe.Footer{SessionName: "Working"}
	s.openSessions()

	return s
}

func TestSessionListShowsTheCurrentEmptySession(t *testing.T) {
	s := fixtureList(t)

	if s.viewer != viewerSessions {
		t.Fatalf("viewer = %v, want the session list", s.viewer)
	}

	requireSessionEntries(t, s.sessionEntries())

	if s.sessions.selected != 1 {
		t.Errorf("initial selection = %d, want the current session", s.sessions.selected)
	}

	text := ansi.Strip(strings.Join(s.sessionListBlock().Lines, "\n"))
	requireText(t, text, "Sessions", "New session", "● Working", "Alpha plan", "Beta fix", "Type to filter",
		"enter choose", "r rename", "d delete", "esc close")
}

func TestSessionListFiltersFuzzyTitles(t *testing.T) {
	s := fixtureList(t)

	for _, ch := range "alp" {
		if !s.sessionsInput(string(ch)) {
			t.Fatalf("filter did not take %q", ch)
		}
	}

	entries := s.sessionEntries()
	if len(entries) != 1 || entries[0].title != "Alpha plan" {
		t.Fatalf("filtered entries = %+v, want only Alpha plan", entries)
	}

	text := ansi.Strip(strings.Join(s.sessionListBlock().Lines, "\n"))
	requireText(t, text, "> alp", "Alpha plan")

	for _, gone := range []string{"Beta fix", "New session", "● Working"} {
		if strings.Contains(text, gone) {
			t.Errorf("filtered dialog still shows %q:\n%s", gone, text)
		}
	}

	if !s.sessionsInput("\x1b") || s.viewer != viewerNone {
		t.Fatalf("esc left viewer %v", s.viewer)
	}
}

func TestSessionListChooseClosesTheListBeforeSending(t *testing.T) {
	s := fixtureList(t)
	s.dock = nodes{{id: "ed", node: fe.Editor{Sendable: true}}}

	var (
		sent         []string
		viewerAtSend viewerKind
	)

	s.env.Send = func(text string) {
		sent = append(sent, text)
		viewerAtSend = s.viewer
	}

	s.sessionsInput("\x1b[H")
	s.sessionsInput("\r")

	if len(sent) != 1 || sent[0] != "/new" || viewerAtSend != viewerNone || s.viewer != viewerNone {
		t.Fatalf("New session: sent %v, viewer at send %v, viewer now %v", sent, viewerAtSend, s.viewer)
	}

	s.openSessions()
	s.sessionsInput("\x1b[B")
	s.sessionsInput("\r")

	if len(sent) != 2 || sent[1] != "/sessions switch alpha-id" || viewerAtSend != viewerNone ||
		s.viewer != viewerNone {
		t.Fatalf("pick session: sent %v, viewer at send %v, viewer now %v", sent, viewerAtSend, s.viewer)
	}

	s.openSessions()
	s.sessionsInput("\r")

	if len(sent) != 2 || s.viewer != viewerNone {
		t.Fatalf("current empty session: sent %v, viewer %v; want no command and the list closed", sent, s.viewer)
	}
}

func TestSessionListClickPicksTheRow(t *testing.T) {
	s := fixtureList(t)
	s.dock = nodes{{id: "ed", node: fe.Editor{Sendable: true}}}

	var sent []string

	s.env.Send = func(text string) { sent = append(sent, text) }

	index := 0

	for i, e := range s.sessionEntries() {
		if e.id == "alpha-id" {
			index = i
		}
	}

	s.hot.Reset()
	s.hot.Add(hotTarget{ID: hotID(kindRow, strconv.Itoa(index)), Row: 5, From: 2, To: 40})

	if !s.sessionsClick(mousePoint{Row: 5, Col: 3}) {
		t.Fatal("clicking a session row did not pick it")
	}

	if len(sent) != 1 || sent[0] != "/sessions switch alpha-id" || s.viewer != viewerNone {
		t.Fatalf("click: sent %v, viewer %v", sent, s.viewer)
	}

	if s.sessionsClick(mousePoint{Row: 30, Col: 3}) {
		t.Error("a click outside the rows picked something")
	}
}

func TestSessionListRenamesTheCurrentEmptySession(t *testing.T) {
	s := fixtureList(t)
	s.dock = nodes{{id: "ed", node: fe.Editor{Sendable: true}}}

	var (
		sent         []string
		viewerAtSend viewerKind
	)

	s.env.Send = func(text string) {
		sent = append(sent, text)
		viewerAtSend = s.viewer
	}

	if !s.sessionsInput("r") || s.sessions.rename == nil {
		t.Fatal("r did not open the rename input on the current session")
	}

	text := ansi.Strip(strings.Join(s.sessionListBlock().Lines, "\n"))
	requireText(t, text, "Rename session", "enter rename", "esc cancel")

	s.sessionsInput("\r")

	if s.sessions.rename == nil || len(sent) != 0 {
		t.Fatalf("empty rename: input %+v, sent %v; want it still open and nothing sent", s.sessions.rename, sent)
	}

	s.sessionsInput("Renamed plan")
	s.sessionsInput("\r")

	if len(sent) != 1 || sent[0] != "/sessions rename  Renamed plan" || viewerAtSend != viewerNone ||
		s.viewer != viewerNone || s.sessions.rename != nil {
		t.Fatalf("rename: sent %v, viewer at send %v, viewer now %v, input %+v", sent, viewerAtSend, s.viewer,
			s.sessions.rename)
	}
}

func TestSessionListRenamesTheHighlightedSession(t *testing.T) {
	s := fixtureList(t)
	s.dock = nodes{{id: "ed", node: fe.Editor{Sendable: true}}}

	var sent []string

	s.env.Send = func(text string) { sent = append(sent, text) }

	s.sessionsInput("\x1b[B")
	s.sessionsInput("r")
	s.sessionsInput("Alpha renamed")
	s.sessionsInput("\r")

	if len(sent) != 1 || sent[0] != "/sessions rename alpha-id Alpha renamed" || s.viewer != viewerNone {
		t.Fatalf("sent %v, viewer %v; want the highlighted session renamed and the list closed", sent, s.viewer)
	}
}

func TestSessionListRenameCancelsBackToList(t *testing.T) {
	s := fixtureList(t)
	s.dock = nodes{{id: "ed", node: fe.Editor{Sendable: true}}}

	var sent []string

	s.env.Send = func(text string) { sent = append(sent, text) }

	s.sessionsInput("r")
	s.sessionsInput("Draft")
	s.sessionsInput("\x1b")

	if s.sessions.rename != nil || s.viewer != viewerSessions || len(sent) != 0 {
		t.Fatalf("esc: input %+v, viewer %v, sent %v; want the list back and nothing sent", s.sessions.rename,
			s.viewer, sent)
	}

	text := ansi.Strip(strings.Join(s.sessionListBlock().Lines, "\n"))
	requireText(t, text, "Sessions", "New session")
}

func TestSessionListRenameKeysStayFilterTextWhileFiltering(t *testing.T) {
	s := fixtureList(t)

	for _, ch := range "alp" {
		s.sessionsInput(string(ch))
	}

	s.sessionsInput("r")

	if s.sessions.rename != nil || s.sessions.filter.String() != "alpr" {
		t.Fatalf("plain r: input %+v, filter %q; want the letter in the filter", s.sessions.rename,
			s.sessions.filter.String())
	}

	s.sessionsInput("\x7f")

	if !s.sessionsInput("\x1br") || s.sessions.rename == nil || s.sessions.rename.id != "alpha-id" {
		t.Fatalf("alt+r: input %+v, want the filtered session's rename input", s.sessions.rename)
	}
}

func TestSessionListDeletesTheHighlightedSessionAfterConfirmation(t *testing.T) {
	s := fixtureList(t)
	s.dock = nodes{{id: "ed", node: fe.Editor{Sendable: true}}}

	var (
		sent         []string
		viewerAtSend viewerKind
	)

	s.env.Send = func(text string) {
		sent = append(sent, text)
		viewerAtSend = s.viewer
	}

	s.sessionsInput("\x1b[B")

	if !s.sessionsInput("d") || s.sessions.confirm == nil {
		t.Fatal("d did not open the delete confirmation on the highlighted session")
	}

	if s.sessions.confirm.id != "alpha-id" || len(sent) != 0 || s.viewer != viewerSessions {
		t.Fatalf("confirm = %+v, sent %v, viewer %v; want Alpha's confirmation and nothing sent yet",
			s.sessions.confirm, sent, s.viewer)
	}

	text := ansi.Strip(strings.Join(s.sessionListBlock().Lines, "\n"))
	requireText(t, text, "Delete session", `Delete "Alpha plan"? This cannot be undone.`, "y delete", "esc cancel")

	s.sessionsInput("y")

	if len(sent) != 1 || sent[0] != "/sessions delete alpha-id" || viewerAtSend != viewerNone ||
		s.viewer != viewerNone || s.sessions.confirm != nil {
		t.Fatalf("delete: sent %v, viewer at send %v, viewer now %v, confirm %+v", sent, viewerAtSend, s.viewer,
			s.sessions.confirm)
	}
}

func TestSessionListDeleteConfirmationCancelsBackToList(t *testing.T) {
	s := fixtureList(t)
	s.dock = nodes{{id: "ed", node: fe.Editor{Sendable: true}}}

	var sent []string

	s.env.Send = func(text string) { sent = append(sent, text) }

	s.sessionsInput("\x1b[B")
	s.sessionsInput("d")
	s.sessionsInput("\x1b")

	if s.sessions.confirm != nil || s.viewer != viewerSessions || len(sent) != 0 {
		t.Fatalf("esc: confirm %+v, viewer %v, sent %v; want the list back and nothing sent", s.sessions.confirm,
			s.viewer, sent)
	}

	text := ansi.Strip(strings.Join(s.sessionListBlock().Lines, "\n"))
	requireText(t, text, "Sessions", "New session", "Alpha plan", "d delete")
}

func TestSessionListRefusesToDeleteTheCurrentSession(t *testing.T) {
	s := fixtureList(t)

	t.Cleanup(func() {
		if s.mouse.toastTimer != nil {
			s.mouse.toastTimer.Stop()
		}
	})

	if !s.sessionsInput("d") {
		t.Fatal("d was not taken")
	}

	if s.sessions.confirm != nil || s.mouse.toast != "Cannot delete the current session" ||
		s.mouse.toastLevel != fe.ToastError || s.sessions.filter.String() != "" {
		t.Fatalf("confirm %+v, toast %q level %v, filter %q; want the refusal toast and the list open",
			s.sessions.confirm, s.mouse.toast, s.mouse.toastLevel, s.sessions.filter.String())
	}
}

func TestSessionListDeleteKeysStayFilterTextWhileFiltering(t *testing.T) {
	s := fixtureList(t)

	for _, ch := range "alp" {
		s.sessionsInput(string(ch))
	}

	s.sessionsInput("d")

	if s.sessions.confirm != nil || s.sessions.filter.String() != "alpd" {
		t.Fatalf("plain d: confirm %+v, filter %q; want the letter in the filter", s.sessions.confirm,
			s.sessions.filter.String())
	}

	s.sessionsInput("\x7f")

	if !s.sessionsInput("\x1bd") || s.sessions.confirm == nil || s.sessions.confirm.id != "alpha-id" {
		t.Fatalf("alt+d: confirm %+v, want the filtered session's delete confirmation", s.sessions.confirm)
	}
}
