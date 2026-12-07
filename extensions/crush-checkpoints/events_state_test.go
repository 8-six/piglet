package crushcheckpoints

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAttachReopensTheStoreForANewSession(t *testing.T) {
	agent, ws := t.TempDir(), t.TempDir()
	c := &checkpoints{settings: config{Enabled: true}}

	err := c.attach(agent, ws, "one")
	if err != nil {
		t.Fatal(err)
	}

	first := c.store

	err = c.attach(agent, ws, "one")
	if err != nil || c.store != first {
		t.Fatalf("same session reopened the store: %v", err)
	}

	err = c.attach(agent, ws, "two")
	if err != nil {
		t.Fatal(err)
	}

	if c.store == first || c.session != "two" {
		t.Fatalf("store kept for session %q", c.session)
	}

	for _, id := range []string{"one", "two"} {
		_, err = os.Stat(filepath.Join(agent, "pig-crush", "checkpoints", id, "blobs"))
		if err != nil {
			t.Errorf("no store directory for session %s: %v", id, err)
		}
	}
}

func TestAttachDropsTheStoreWhenOff(t *testing.T) {
	c := &checkpoints{settings: config{Enabled: true}}

	err := c.attach(t.TempDir(), t.TempDir(), "one")
	if err != nil || c.store == nil {
		t.Fatalf("attach = %v", err)
	}

	c.settings.Enabled = false

	err = c.attach("", "", "one")
	if err != nil || c.store != nil {
		t.Fatalf("store kept after turning off: %v", err)
	}
}

func TestToolResultLandsInTheTurnThatStartedTheCall(t *testing.T) {
	ws := t.TempDir()
	a, b := filepath.Join(ws, "a"), filepath.Join(ws, "b")

	for _, p := range []string{a, b} {
		err := os.WriteFile(p, []byte("0"), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	c := &checkpoints{settings: config{Enabled: true}}

	err := c.attach(t.TempDir(), ws, "s")
	if err != nil {
		t.Fatal(err)
	}

	st := c.store

	st.Begin("A")

	turnA, err := st.Before(a)
	if err != nil {
		t.Fatal(err)
	}

	c.startCall("call-a", turnA)

	st.Begin("B") // starts before A's result arrives

	turnB, err := st.Before(b)
	if err != nil {
		t.Fatal(err)
	}

	c.startCall("call-b", turnB)

	err = os.WriteFile(a, []byte("A-after"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = st.After(c.endCall("call-a"), a)
	if err != nil {
		t.Fatal(err)
	}

	if got := c.endCall("call-a"); got != 0 {
		t.Errorf("a finished call is remembered: %d", got)
	}

	// Without the call id the result would have gone to B, which never kept a: A's checkpoint would stay "unchanged".
	turns := st.Summary().Turns
	if len(turns) != 2 || turns[0].Files[0].Change != "modified" {
		t.Fatalf("turns = %+v", turns)
	}
}
