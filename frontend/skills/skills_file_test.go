package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "SKILL.md")

	err := os.WriteFile(path, []byte("---\nname: x\n---\nbody"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	got, readErr := Read(path)
	if readErr != nil || got != "---\nname: x\n---\nbody" {
		t.Errorf("Read = %q, %v", got, readErr)
	}

	_, err = Read("")
	if err == nil {
		t.Error("an empty path read without error")
	}

	_, err = Read(filepath.Join(dir, "missing.md"))
	if err == nil {
		t.Error("a missing file read without error")
	}

	err = os.WriteFile(path, []byte(strings.Repeat("a", maxBytes+10)), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if got, _ := Read(path); len(got) != maxBytes {
		t.Errorf("read %d bytes, want the %d limit", len(got), maxBytes)
	}
}
