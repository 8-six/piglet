package subagent

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHandoff_RoundTripAndUnsafeIDs(t *testing.T) {
	dir := HandoffDir(t.TempDir())

	err := WriteHandoff(dir, "s1", Handoff{RunID: "r", Depth: 1})
	if err != nil {
		t.Fatal(err)
	}

	h, ok, err := ReadHandoff(dir, "s1")
	if err != nil || !ok || h.RunID != "r" {
		t.Errorf("handoff = %+v, %v, %v", h, ok, err)
	}

	RemoveHandoff(dir, "s1")

	for _, id := range []string{"s1", "", "../x", "a/b"} {
		_, ok, err = ReadHandoff(dir, id)
		if ok || err != nil {
			t.Errorf("read %q = %v, %v", id, ok, err)
		}
	}
}

func TestHandoff_RefusesUnsafeIDsAndBadFiles(t *testing.T) {
	dir := t.TempDir()

	err := WriteHandoff(dir, "..", Handoff{})
	if !errors.Is(err, errInvalidSessionID) {
		t.Errorf("unsafe = %v", err)
	}

	err = os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = ReadHandoff(dir, "bad")
	if err == nil {
		t.Error("bad JSON was accepted")
	}

	if HandoffDir("") == "" || TranscriptDir("/a") != filepath.Join("/a", "pig-durable", "sessions") {
		t.Error("directories are wrong")
	}
}
