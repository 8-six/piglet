package piglincore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoredSession_FindsAFileInAnotherFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	here, there := filepath.Join(root, "--here--"), filepath.Join(root, "--there--")
	want := filepath.Join(there, "2026_abc.jsonl")

	for _, dir := range []string{here, there} {
		err := os.Mkdir(dir, 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := os.WriteFile(want, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if got := storedSession(here, "abc"); got != want {
		t.Errorf("path = %q", got)
	}

	if storedSession(here, "bc") != "" || storedSession(root, "abc") != "" {
		t.Error("another id or a custom directory has the session")
	}

	if !sameStore(here, there) || sameStore(here, root) || sameStore(filepath.Join(root, "x"), there) {
		t.Error("only PiG's own folders share a store")
	}
}
