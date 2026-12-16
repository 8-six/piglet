package crush

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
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
		{Path: sessionFile, ID: "current-id", Name: &name, Modified: now.Add(-time.Minute)},
		{Path: "/sessions/old.jsonl", ID: "old-id", FirstMessage: "fix the bug", Modified: now.Add(-3 * time.Hour)},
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

	text := noticeText(t, h)
	if !strings.HasPrefix(text, "Sessions:\n● current work  1m\n  fix the bug  3h") {
		t.Errorf("notice = %q, want the sessions newest first with the current one marked", text)
	}
}

func TestSessionsCommandOpensTheOwnListWithAUI(t *testing.T) {
	h, _ := session(t, hosttest.Options{})

	if res := h.Command("sessions", ""); res.Error != nil {
		t.Fatalf("/sessions failed: %s", res.Error.Message)
	}

	custom := h.Called("ui.custom")
	if len(custom) != 1 || !strings.Contains(string(custom[0].Args), `"anchor":"center"`) ||
		!strings.Contains(string(custom[0].Args), `"width":68`) {
		t.Fatalf("ui.custom calls = %+v, want one centred marker overlay", custom)
	}

	if selects := h.Called("ui.select"); len(selects) != 0 {
		t.Errorf("ui.select calls = %+v, want the frontend's own list", selects)
	}

	if notes := h.Called("ui.notify"); len(notes) != 0 {
		t.Errorf("notify calls = %+v, want the overlay alone", notes)
	}
}

func TestSessionsCommandNoticeInRPCMode(t *testing.T) {
	h, _ := session(t, hosttest.Options{Mode: "rpc"})
	h.Answers["sessionGraph.async"] = sessionList(t)

	if res := h.Command("sessions", ""); res.Error != nil {
		t.Fatalf("/sessions failed: %s", res.Error.Message)
	}

	if text := noticeText(t, h); !strings.Contains(text, "current work") {
		t.Errorf("notice = %q, want the session list", text)
	}

	if custom := h.Called("ui.custom"); len(custom) != 0 {
		t.Errorf("ui.custom calls = %+v, want no overlay in RPC mode", custom)
	}
}

func TestSessionsSwitchFindsByIDAndSkipsTheCurrentSession(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		switchPath string
		wantErr    string
	}{
		{name: "an older session", id: "old-id", switchPath: "/sessions/old.jsonl"},
		{name: "the current session", id: "current-id"},
		{name: "an unknown id", id: "nope", wantErr: "nope"},
		{name: "no id", id: "", wantErr: "missing"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := session(t, hosttest.Options{})
			h.Answers["sessionGraph.async"] = sessionList(t)

			res := h.Command("sessions", "switch "+tt.id)
			checkSwitchResult(t, res, tt.wantErr)
			checkSwitchCalls(t, h, tt.switchPath)

			if tt.wantErr == "" {
				if calls := h.Called("ui.select"); len(calls) != 0 {
					t.Errorf("ui.select calls = %+v, want the silent switch", calls)
				}

				if calls := h.Called("ui.custom"); len(calls) != 0 {
					t.Errorf("ui.custom calls = %+v, want no overlay for a switch", calls)
				}
			}
		})
	}
}

// checkSwitchResult fails when res has an error, or lacks one that names wantErr.
func checkSwitchResult(t *testing.T, res *hosttest.Response, wantErr string) {
	t.Helper()

	if wantErr == "" {
		if res.Error != nil {
			t.Fatalf("/sessions switch failed: %s", res.Error.Message)
		}

		return
	}

	if res.Error == nil || !strings.Contains(res.Error.Message, wantErr) {
		t.Fatalf("error = %v, want one naming %q", res.Error, wantErr)
	}
}

// checkSwitchCalls checks that the command switched to path, or did not switch when path is empty.
func checkSwitchCalls(t *testing.T, h *hosttest.Host, path string) {
	t.Helper()

	switched := h.Called("switchSession")
	if path == "" {
		if len(switched) != 0 {
			t.Fatalf("switch calls = %+v, want none", switched)
		}

		return
	}

	if len(switched) != 1 || !strings.Contains(string(switched[0].Args), path) {
		t.Fatalf("switch calls = %+v, want one to %s", switched, path)
	}
}

func TestSessionsUnknownSubcommandFails(t *testing.T) {
	h, _ := session(t, hosttest.Options{})

	res := h.Command("sessions", "bogus")
	if res.Error == nil || !strings.Contains(res.Error.Message, "bogus") {
		t.Fatalf("error = %v, want one naming the subcommand", res.Error)
	}
}

func TestSessionNameCollapsesControlRunsAndTrims(t *testing.T) {
	tests := []struct{ raw, want string }{
		{"Alpha plan", "Alpha plan"},
		{"  Alpha\tplan  ", "Alpha plan"},
		{"Alpha\nplan\r\nnext", "Alpha plan next"},
		{"Alpha\x01\x7f\n\tplan", "Alpha plan"},
		{"\n\t \x01", ""},
	}

	for _, tt := range tests {
		if got := sessionName(tt.raw); got != tt.want {
			t.Errorf("sessionName(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestSessionsRenameCurrentSessionSetsItsName(t *testing.T) {
	h, _ := session(t, hosttest.Options{})
	h.Answers["sessionGraph.async"] = sessionList(t)

	if res := h.Command("sessions", "rename current-id  Fresh\tName\nLine"); res.Error != nil {
		t.Fatalf("rename failed: %s", res.Error.Message)
	}

	if got := callStringArgument(t, h, "setSessionName", "name"); got != "Fresh Name Line" {
		t.Errorf("setSessionName name = %q, want %q", got, "Fresh Name Line")
	}

	if calls := h.Called("sessionGraph.new"); len(calls) != 0 {
		t.Errorf("sessionGraph.new calls = %+v, want the current session named in place", calls)
	}
}

func TestSessionsRenameEmptyIDNamesTheCurrentSession(t *testing.T) {
	h, _ := session(t, hosttest.Options{})

	if res := h.Command("sessions", "rename  Current\tName"); res.Error != nil {
		t.Fatalf("rename failed: %s", res.Error.Message)
	}

	if got := callStringArgument(t, h, "setSessionName", "name"); got != "Current Name" {
		t.Errorf("setSessionName name = %q, want %q", got, "Current Name")
	}

	if calls := h.Called("sessionGraph.async"); len(calls) != 0 {
		t.Errorf("sessionGraph.async calls = %+v, want no listing for the current session", calls)
	}
}

func TestSessionsRenameAnotherSessionAppendsSessionInfo(t *testing.T) {
	h, _ := session(t, hosttest.Options{})
	h.Answers["sessionGraph.async"] = sessionList(t)
	h.Answers["sessionGraph.new"] = `{"result":{"handle":"mgr-1"}}`
	h.Answers["sessionGraph.call"] = `{"result":"entry-1"}`

	if res := h.Command("sessions", "rename old-id  Old\tname\nnext"); res.Error != nil {
		t.Fatalf("rename failed: %s", res.Error.Message)
	}

	opened := h.Called("sessionGraph.new")
	if len(opened) != 1 || !strings.Contains(string(opened[0].Args), `"op":"open"`) ||
		!strings.Contains(string(opened[0].Args), "/sessions/old.jsonl") {
		t.Fatalf("sessionGraph.new calls = %+v, want opening the older session", opened)
	}

	appended := h.Called("sessionGraph.call")
	if len(appended) != 1 || !strings.Contains(string(appended[0].Args), `"method":"appendSessionInfo"`) ||
		!strings.Contains(string(appended[0].Args), `"Old name next"`) {
		t.Fatalf("sessionGraph.call calls = %+v, want appendSessionInfo with the collapsed name", appended)
	}

	if calls := h.Called("setSessionName"); len(calls) != 0 {
		t.Errorf("setSessionName calls = %+v, want another session renamed through its manager", calls)
	}
}

func TestSessionsRenameRejectsAnEmptyName(t *testing.T) {
	for _, args := range []string{"rename old-id", "rename old-id  \t\n", "rename  \t\n", "rename"} {
		h, _ := session(t, hosttest.Options{})

		res := h.Command("sessions", args)
		if res.Error == nil || !strings.Contains(res.Error.Message, "name") {
			t.Fatalf("/sessions %q error = %v, want an empty-name error", args, res.Error)
		}

		if calls := h.Called("setSessionName"); len(calls) != 0 {
			t.Errorf("/sessions %q renamed the current session", args)
		}
	}
}

func TestSessionsRenameUnknownIDFails(t *testing.T) {
	h, _ := session(t, hosttest.Options{})
	h.Answers["sessionGraph.async"] = sessionList(t)

	res := h.Command("sessions", "rename nope  Name")
	if res.Error == nil || !strings.Contains(res.Error.Message, "nope") {
		t.Fatalf("error = %v, want one naming the unknown id", res.Error)
	}

	if calls := h.Called("sessionGraph.new"); len(calls) != 0 {
		t.Errorf("sessionGraph.new calls = %+v, want no session opened", calls)
	}
}

// callStringArgument returns the string argument name of the last call to method.
func callStringArgument(t *testing.T, h *hosttest.Host, method, name string) string {
	t.Helper()

	calls := h.Called(method)
	if len(calls) == 0 {
		t.Fatalf("no %s call", method)
	}

	var args map[string]string

	err := json.Unmarshal(calls[len(calls)-1].Args, &args)
	if err != nil {
		t.Fatal(err)
	}

	return args[name]
}

// writeSessionFile writes a minimal session file with header id at path.
func writeSessionFile(t *testing.T, path, id string) {
	t.Helper()

	header, err := json.Marshal(map[string]any{
		"type": "session", "version": 3, "id": id, "timestamp": "2026-12-15T00:00:00Z", "cwd": "/work",
	})
	if err != nil {
		t.Fatal(err)
	}

	err = os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, append(header, '\n'), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

// answerSessionList makes the host's session list contain infos.
func answerSessionList(t *testing.T, h *hosttest.Host, infos ...sdk.SessionInfo) {
	t.Helper()

	data, err := json.Marshal(map[string]any{"result": infos})
	if err != nil {
		t.Fatal(err)
	}

	h.Answers["sessionGraph.async"] = string(data)
}

// writeSidecars creates a session's live file, items directory and checkpoints store, and returns their paths.
func writeSidecars(t *testing.T, agentDir, id, sessionPath string) (live, items, checkpoints string) {
	t.Helper()

	live = livePath(agentDir, sessionPath)
	items = itemsDir(live)
	checkpoints = filepath.Join(agentDir, "pig-crush", "checkpoints", id)

	for _, dir := range []string{filepath.Dir(live), items, checkpoints} {
		err := os.MkdirAll(dir, 0o750)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := os.WriteFile(live, []byte("{}"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(items, "item.txt"), []byte("text"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(checkpoints, "state.json"), []byte("{}"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return live, items, checkpoints
}

// requireGone fails when path still exists.
func requireGone(t *testing.T, path string) {
	t.Helper()

	_, err := os.Lstat(path)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s still exists or failed stat: %v", path, err)
	}
}

// requireExists fails when path does not exist.
func requireExists(t *testing.T, path string) {
	t.Helper()

	_, err := os.Stat(path)
	if err != nil {
		t.Errorf("%s is gone: %v", path, err)
	}
}

func TestSessionsDeleteRemovesFileAndSidecars(t *testing.T) {
	dir := t.TempDir()
	current, old := filepath.Join(dir, "current.jsonl"), filepath.Join(dir, "old.jsonl")
	writeSessionFile(t, current, "current-id")
	writeSessionFile(t, old, "old-id")

	h, _ := sessionAt(t, hosttest.Options{}, current)

	agentDir, err := sdk.AgentDir()
	if err != nil {
		t.Fatal(err)
	}

	live, items, checkpoints := writeSidecars(t, agentDir, "old-id", old)
	currentLive, currentItems, currentCheckpoints := writeSidecars(t, agentDir, "current-id", current)
	answerSessionList(t, h,
		sdk.SessionInfo{Path: current, ID: "current-id"},
		sdk.SessionInfo{Path: old, ID: "old-id"},
	)

	if res := h.Command("sessions", "delete old-id"); res.Error != nil {
		t.Fatalf("delete failed: %s", res.Error.Message)
	}

	requireGone(t, old)
	requireExists(t, current)
	requireGone(t, live)
	requireGone(t, items)
	requireGone(t, checkpoints)
	requireExists(t, currentLive)
	requireExists(t, currentItems)
	requireExists(t, currentCheckpoints)

	if calls := h.Called("ui.notify"); len(calls) != 0 {
		t.Errorf("notify calls = %+v, want a silent delete", calls)
	}
}

func TestSessionsDeleteRefusesTheCurrentSession(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "current.jsonl")
	writeSessionFile(t, current, "current-id")

	h, _ := sessionAt(t, hosttest.Options{}, current)

	agent, err := sdk.AgentDir()
	if err != nil {
		t.Fatal(err)
	}

	live, items, checkpoints := writeSidecars(t, agent, "current-id", current)
	answerSessionList(t, h, sdk.SessionInfo{Path: current, ID: "current-id"})

	res := h.Command("sessions", "delete current-id")
	if res.Error == nil || !strings.Contains(res.Error.Message, "current") {
		t.Fatalf("error = %v, want the current session refused", res.Error)
	}

	requireExists(t, current)
	requireExists(t, live)
	requireExists(t, items)
	requireExists(t, checkpoints)
}

func TestSessionsDeleteRejectsAnUnknownOrMissingID(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "current.jsonl")
	writeSessionFile(t, current, "current-id")

	h, _ := sessionAt(t, hosttest.Options{}, current)
	answerSessionList(t, h, sdk.SessionInfo{Path: current, ID: "current-id"})

	res := h.Command("sessions", "delete nope")
	if res.Error == nil || !strings.Contains(res.Error.Message, "nope") {
		t.Fatalf("error = %v, want one naming the unknown id", res.Error)
	}

	res = h.Command("sessions", "delete")
	if res.Error == nil || !strings.Contains(res.Error.Message, "missing") {
		t.Fatalf("error = %v, want a missing-id error", res.Error)
	}
}

func TestSessionsDeleteRefusesUnsafePaths(t *testing.T) {
	tests := []struct {
		name  string
		id    string
		want  string
		setup func(t *testing.T, dir string) (sdk.SessionInfo, []string)
	}{
		{
			name: "outside the workspace directory", id: "bad-id", want: "unlink",
			setup: func(t *testing.T, _ string) (sdk.SessionInfo, []string) {
				t.Helper()

				outside := filepath.Join(t.TempDir(), "outside.jsonl")
				writeSessionFile(t, outside, "bad-id")

				return sdk.SessionInfo{Path: outside, ID: "bad-id"}, []string{outside}
			},
		},
		{
			name: "not a jsonl file", id: "notes-id", want: "unlink",
			setup: func(t *testing.T, dir string) (sdk.SessionInfo, []string) {
				t.Helper()

				notes := filepath.Join(dir, "notes.txt")

				err := os.WriteFile(notes, []byte("keep"), 0o600)
				if err != nil {
					t.Fatal(err)
				}

				return sdk.SessionInfo{Path: notes, ID: "notes-id"}, []string{notes}
			},
		},
		{
			name: "not directly in the directory", id: "nested-id", want: "unlink",
			setup: func(t *testing.T, dir string) (sdk.SessionInfo, []string) {
				t.Helper()

				nested := filepath.Join(dir, "sub", "nested.jsonl")
				writeSessionFile(t, nested, "nested-id")

				return sdk.SessionInfo{Path: nested, ID: "nested-id"}, []string{nested}
			},
		},
		{
			name: "symlink", id: "link-id", want: "regular",
			setup: func(t *testing.T, dir string) (sdk.SessionInfo, []string) {
				t.Helper()

				target := filepath.Join(t.TempDir(), "target.jsonl")
				writeSessionFile(t, target, "target-id")

				link := filepath.Join(dir, "link.jsonl")

				err := os.Symlink(target, link)
				if err != nil {
					t.Fatal(err)
				}

				return sdk.SessionInfo{Path: link, ID: "link-id"}, []string{link, target}
			},
		},
		{
			name: "directory", id: "folder-id", want: "regular",
			setup: func(t *testing.T, dir string) (sdk.SessionInfo, []string) {
				t.Helper()

				folder := filepath.Join(dir, "folder.jsonl")

				err := os.Mkdir(folder, 0o750)
				if err != nil {
					t.Fatal(err)
				}

				return sdk.SessionInfo{Path: folder, ID: "folder-id"}, []string{folder}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			current := filepath.Join(dir, "current.jsonl")
			writeSessionFile(t, current, "current-id")

			info, kept := tt.setup(t, dir)

			h, _ := sessionAt(t, hosttest.Options{}, current)
			answerSessionList(t, h, sdk.SessionInfo{Path: current, ID: "current-id"}, info)

			res := h.Command("sessions", "delete "+tt.id)
			if res.Error == nil || !strings.Contains(res.Error.Message, tt.want) {
				t.Fatalf("error = %v, want %q", res.Error, tt.want)
			}

			for _, path := range kept {
				requireExists(t, path)
			}
		})
	}
}
