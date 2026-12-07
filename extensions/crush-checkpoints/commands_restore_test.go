package crushcheckpoints

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-checkpoints/internal/store"
)

// fakeTerminal answers the confirmation and records what the user and the model were told.
type fakeTerminal struct {
	cwd      string
	confirm  bool
	asked    int
	notices  []string
	messages []string
}

func (f *fakeTerminal) HasUI() bool { return true }

func (f *fakeTerminal) Cwd() string { return f.cwd }

func (f *fakeTerminal) Notify(message, _ string) { f.notices = append(f.notices, message) }

func (f *fakeTerminal) Confirm(_, _ string) (any, error) {
	f.asked++

	return f.confirm, nil
}

func (f *fakeTerminal) SendMessage(_, content string, _ bool, _ sdk.SendMessageOptions) error {
	f.messages = append(f.messages, content)

	return nil
}

// workspace is three turns, each editing its own file.
type workspace struct {
	c     *checkpoints
	term  *fakeTerminal
	files []string
}

func newWorkspace(t *testing.T) *workspace {
	t.Helper()

	ws := t.TempDir()
	w := &workspace{term: &fakeTerminal{cwd: ws}, c: &checkpoints{settings: config{Enabled: true}}}

	err := w.c.attach(t.TempDir(), ws, "s")
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"a", "b", "c"} {
		p := filepath.Join(ws, name)
		w.files = append(w.files, p)
		w.write(t, p, name+"0")
		w.c.store.Begin("turn " + name)

		turn, err := w.c.store.Before(p)
		if err != nil {
			t.Fatal(err)
		}

		w.write(t, p, name+"1")

		err = w.c.store.After(turn, p)
		if err != nil {
			t.Fatal(err)
		}
	}

	return w
}

func (w *workspace) write(t *testing.T, p, content string) {
	t.Helper()

	err := os.WriteFile(p, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func (w *workspace) read(t *testing.T, i int) string {
	t.Helper()

	b, err := os.ReadFile(w.files[i])
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// restoreTo runs "/restore 1" through the command's own path.
func (w *workspace) restoreTo(t *testing.T, id int, args string) error {
	t.Helper()

	return w.c.restore(w.term, "Restored", "/restore "+strconv.Itoa(id), args, func(st *store.Store) run {
		return func(force bool) ([]store.Turn, []store.Conflict, error) { return st.UndoTo(id, force) }
	})
}

func TestRestoreConflictOnTheFirstTurnDeclined(t *testing.T) {
	w := newWorkspace(t)
	w.write(t, w.files[2], "user") // the newest turn conflicts

	err := w.restoreTo(t, 1, "")
	if err != nil {
		t.Fatal(err)
	}

	if w.term.asked != 1 || w.read(t, 0) != "a1" || w.read(t, 1) != "b1" || w.read(t, 2) != "user" {
		t.Errorf("asked %d, files %s %s %s", w.term.asked, w.read(t, 0), w.read(t, 1), w.read(t, 2))
	}

	if len(w.term.messages) != 0 {
		t.Errorf("the model was told of a restore that did nothing: %v", w.term.messages)
	}
}

func TestRestoreConflictPartwayDeclinedReportsTheCompletedTurns(t *testing.T) {
	w := newWorkspace(t)
	w.write(t, w.files[0], "user") // turn 1 conflicts, turns 3 and 2 are undone first

	err := w.restoreTo(t, 1, "")
	if err != nil {
		t.Fatal(err)
	}

	if w.read(t, 2) != "c0" || w.read(t, 1) != "b0" || w.read(t, 0) != "user" {
		t.Errorf("files %s %s %s", w.read(t, 0), w.read(t, 1), w.read(t, 2))
	}

	if len(w.term.messages) != 1 || !strings.Contains(w.term.messages[0], "b") ||
		!strings.Contains(w.term.messages[0], "c") || strings.Contains(w.term.messages[0], "a1") {
		t.Fatalf("the model was told %v", w.term.messages)
	}

	if !strings.Contains(w.term.messages[0], "#3, #2") {
		t.Errorf("message does not name the completed turns: %q", w.term.messages[0])
	}
}

func TestRestoreConflictAcceptedFinishesTheRestore(t *testing.T) {
	w := newWorkspace(t)
	w.term.confirm = true
	w.write(t, w.files[0], "user")

	err := w.restoreTo(t, 1, "")
	if err != nil {
		t.Fatal(err)
	}

	for i, want := range []string{"a0", "b0", "c0"} {
		if got := w.read(t, i); got != want {
			t.Errorf("file %d = %s, want %s", i, got, want)
		}
	}

	if len(w.term.messages) != 1 || !strings.Contains(w.term.messages[0], "#3, #2, #1") {
		t.Errorf("messages = %v", w.term.messages)
	}
}

func TestRestoreForceSkipsTheQuestion(t *testing.T) {
	w := newWorkspace(t)
	w.write(t, w.files[2], "user")

	err := w.restoreTo(t, 3, "force")
	if err != nil || w.term.asked != 0 || w.read(t, 2) != "c0" {
		t.Errorf("err %v, asked %d, c = %s", err, w.term.asked, w.read(t, 2))
	}
}
