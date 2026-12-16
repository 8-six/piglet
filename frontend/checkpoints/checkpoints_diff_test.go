package checkpoints

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func kept(t *testing.T, text string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "blob")

	err := os.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestReadDiff(t *testing.T) {
	tests := []struct {
		name string
		file File
		want []string // lines that must be there
	}{
		{
			name: "modified",
			file: File{Path: "a.go", Before: kept(t, "one\ntwo\n"), After: kept(t, "one\nthree\n")},
			want: []string{"--- a/a.go", "+++ b/a.go", "-two", "+three", " one"},
		},
		{name: "created", file: File{Path: "n.go", After: kept(t, "new\n")}, want: []string{"+new"}},
		{name: "deleted", file: File{Path: "d.go", Before: kept(t, "old\n")}, want: []string{"-old"}},
		{name: "same", file: File{Path: "s.go", Before: kept(t, "x\n"), After: kept(t, "x\n")}, want: []string{noDiffSame}},
		{name: "binary", file: File{Path: "b", Before: kept(t, "a\x00b"), After: kept(t, "c")}, want: []string{noDiffBinary}},
		{
			name: "incomplete", file: File{Path: "i.go", Before: kept(t, "x"), Incomplete: true},
			want: []string{noDiffIncomplete},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ReadDiff(tt.file)
			if err != nil {
				t.Fatal(err)
			}

			for _, line := range tt.want {
				if !slices.Contains(got, line) {
					t.Errorf("diff %q has no line %q", got, line)
				}
			}
		})
	}
}

func TestReadDiffOfAMissingBlobFails(t *testing.T) {
	_, err := ReadDiff(File{Path: "a.go", Before: filepath.Join(t.TempDir(), "gone")})
	if err == nil {
		t.Error("a missing kept content read as empty")
	}
}

func TestEnterOnAFileAsksForItsDiffAndEscGoesBackOnePage(t *testing.T) {
	v := opened(sample())
	v.Key("\r")
	v.Key("\x1b[B")

	if act, _ := v.Key("\r"); act != Diff {
		t.Fatalf("enter on a file = %v, want Diff", act)
	}

	f, ok := v.DiffTarget()
	if !ok || f.Path != "parser_test.go" {
		t.Fatalf("target = %+v %v, want the second file", f, ok)
	}

	v.ShowDiff(f.Path, []string{"--- a/x", "+added", "-removed", " same"})

	text := ansi.Strip(strings.Join(v.Render(style.Palette{}, area(120, 40), -1).Lines, "\n"))
	for _, want := range []string{"+added", "parser_test.go", "esc back"} {
		if !strings.Contains(text, want) {
			t.Errorf("diff page has no %q:\n%s", want, text)
		}
	}

	if act, _ := v.Key("\x1b"); act != None || !v.Detailed() || v.Diffing() {
		t.Errorf("esc on the diff left detailed %v diffing %v", v.Detailed(), v.Diffing())
	}

	if v.file != 1 {
		t.Errorf("back on the file list the focus moved to %d", v.file)
	}
}

func TestClickFileFocusesOnlyARealFile(t *testing.T) {
	v := opened(sample())

	if v.ClickFile(0) {
		t.Error("a file click on the list page took a file")
	}

	v.Key("\r")

	if !v.ClickFile(1) || v.ClickFile(2) {
		t.Error("ClickFile took the wrong rows")
	}
}
