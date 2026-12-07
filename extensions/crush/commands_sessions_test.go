package crush

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestSessionChoices(t *testing.T) {
	now := time.Unix(100000, 0)
	name := "named"

	infos := []sdk.SessionInfo{
		{Path: "/old", FirstMessage: "hello\nworld", Modified: now.Add(-3 * time.Hour)},
		{Path: "/cur", Name: &name, Modified: now.Add(-time.Minute)},
		{Path: "/dup", FirstMessage: "hello", Modified: now.Add(-3 * time.Hour)},
	}

	labels, paths := sessionChoices(infos, "/cur", now)
	want := []string{"● named  1m", "  hello  3h", "  hello  3h (2)"}

	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Fatalf("labels = %q, want %q", labels, want)
	}

	if paths[labels[0]] != "/cur" || paths[labels[2]] != "/dup" {
		t.Errorf("paths = %v", paths)
	}
}

func TestSessionTitle(t *testing.T) {
	tests := []struct{ name, first, want string }{
		{"named", "ignored", "named"},
		{"  ", "first line\nsecond", "first line"},
		{"", "", "(empty session)"},
		{"", "\n\n", "(empty session)"},
	}

	for _, tt := range tests {
		if got := sessionTitle(tt.name, tt.first); got != tt.want {
			t.Errorf("sessionTitle(%q, %q) = %q, want %q", tt.name, tt.first, got, tt.want)
		}
	}
}

// sessionList is the host's reply to listing the workspace's sessions: a current one and an older one.
func sessionList(t *testing.T) string {
	t.Helper()

	name := "current work"
	now := time.Now()

	data, err := json.Marshal(map[string]any{"result": []sdk.SessionInfo{
		{Path: sessionFile, Name: &name, Modified: now.Add(-time.Minute)},
		{Path: "/sessions/old.jsonl", FirstMessage: "fix the bug", Modified: now.Add(-3 * time.Hour)},
	}})
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func TestSessionsCommandListsThemWithoutAUI(t *testing.T) {
	h, _ := session(t, hosttest.Options{NoUI: true})
	h.Answers["sessionGraph.async"] = sessionList(t)

	if res := h.Command("sessions", ""); res.Error != nil {
		t.Fatalf("/sessions failed: %s", res.Error.Message)
	}

	notes := h.Called("ui.notify")
	if len(notes) != 1 {
		t.Fatalf("notify calls = %+v, want one", notes)
	}

	var note struct {
		Message string `json:"message"`
	}

	err := json.Unmarshal(notes[0].Args, &note)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(note.Message, "Sessions:\n● current work  1m\n  fix the bug  3h") {
		t.Errorf("notice = %q, want the sessions newest first with the current one marked", note.Message)
	}
}

func TestSessionsCommandSwitchesToThePickedSession(t *testing.T) {
	tests := []struct {
		name     string
		reply    string
		switches bool
	}{
		{"an older session", `{"result":{"ok":true,"selected":"  fix the bug  3h"}}`, true},
		{"the current session", `{"result":{"ok":true,"selected":"● current work  1m"}}`, false},
		{"nothing picked", `{"result":{"ok":false}}`, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := session(t, hosttest.Options{})
			h.Answers["sessionGraph.async"] = sessionList(t)
			h.Answers["ui.select"] = tt.reply

			if res := h.Command("sessions", ""); res.Error != nil {
				t.Fatalf("/sessions failed: %s", res.Error.Message)
			}

			switched := h.Called("switchSession")
			if tt.switches != (len(switched) == 1) {
				t.Fatalf("switch calls = %+v, want a switch: %v", switched, tt.switches)
			}

			if tt.switches && !strings.Contains(string(switched[0].Args), "/sessions/old.jsonl") {
				t.Errorf("switch = %s, want the older session", switched[0].Args)
			}
		})
	}
}
