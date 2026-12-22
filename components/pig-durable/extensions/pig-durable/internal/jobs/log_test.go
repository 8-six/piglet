package jobs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateLog_RequiresAPrivateDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")

	f, err := createLog(dir, "x.log")
	if err != nil {
		t.Fatal(err)
	}

	_ = f.Close()

	_, err = createLog(dir, "x.log")
	if err == nil {
		t.Error("an existing log was reused")
	}

	err = os.Chmod(dir, 0o755) //nolint:gosec // the unsafe mode is the point
	if err != nil {
		t.Fatal(err)
	}

	_, err = createLog(dir, "y.log")
	if !errors.Is(err, errUnsafeDirectory) {
		t.Errorf("open directory = %v", err)
	}
}

func TestTail_DropsThePartialFirstLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")

	err := os.WriteFile(path, []byte("first\nsecond\nthird\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	all, err := Tail(path, 100)
	if err != nil || all != "first\nsecond\nthird\n" {
		t.Errorf("all = %q, %v", all, err)
	}

	some, err := Tail(path, 9)
	if err != nil || some != "[... 10 earlier bytes in the log]\nthird\n" {
		t.Errorf("tail = %q, %v", some, err)
	}

	link := path + ".link"

	err = os.Symlink(path, link)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Tail(link, 10)
	if err == nil {
		t.Error("a symlink was followed")
	}

	_, err = Tail(filepath.Dir(path), 10)
	if !errors.Is(err, errUnsafeLog) {
		t.Errorf("directory = %v", err)
	}
}

func TestLimitedWriter_KeepsHeadAndTail(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = f.Close() }()

	w := &limitedWriter{file: f, remaining: 4}

	for _, part := range []string{"abcd", "efgh", "END"} {
		n, werr := w.Write([]byte(part))
		if werr != nil || n != len(part) {
			t.Fatalf("write %q = %d, %v", part, n, werr)
		}
	}

	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}

	got := string(data)
	if !strings.Contains(got, truncationMarker) || !strings.HasSuffix(got, "efghEND") {
		t.Errorf("log = %q", got)
	}
}
