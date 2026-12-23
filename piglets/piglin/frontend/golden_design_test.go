package frontend

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// TestScreens_FollowTheDesignRules checks the golden dialogs against the rules of DESIGN_KIT.md that a screen can show:
// every frame is a rectangle, a blank row sits above the hint line, and the scroll bar keeps a blank between it and
// the text.
func TestScreens_FollowTheDesignRules(t *testing.T) {
	t.Parallel()

	paths, err := filepath.Glob(filepath.Join("testdata", "golden", "*.golden"))
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range paths {
		name, _, _ := strings.Cut(filepath.Base(path), "-")
		if !dialogScreens[name] {
			continue
		}

		raw, err := os.ReadFile(path) //nolint:gosec // test data under testdata
		if err != nil {
			t.Fatal(err)
		}

		for _, problem := range frameProblems(strings.Split(ansi.Strip(string(raw)), "\n")) {
			t.Errorf("%s: %s", filepath.Base(path), problem)
		}
	}
}

// dialogScreens are the golden screens that show one dialog frame.
var dialogScreens = map[string]bool{"commands": true, "context": true, "quota": true, paletteSettings: true} //nolint:gochecknoglobals,lll // a fixed set

// frameProblems lists where the first frame of lines breaks a rule.
func frameProblems(lines []string) []string {
	top, bottom := frameBounds(lines)
	if top < 0 || bottom-top < 2 {
		return []string{"no frame"}
	}

	var problems []string

	width := ansi.StringWidth(strings.TrimSpace(lines[top]))

	for _, line := range lines[top : bottom+1] {
		problems = append(problems, rowProblems(strings.TrimSpace(line), width)...)
	}

	above := strings.Trim(strings.TrimSpace(lines[bottom-2]), "│ ")
	if strings.Contains(above, " "+style.Bullet+" ") { // the hints took two rows
		above = strings.Trim(strings.TrimSpace(lines[bottom-3]), "│ ")
	}

	if bottom-top > 3 && above != "" {
		problems = append(problems, "no blank row above the hint line: "+above)
	}

	return problems
}

// frameBounds are the lines of the first frame's top and bottom borders, -1 when there is none.
func frameBounds(lines []string) (top, bottom int) {
	top = slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "╭") })
	if top < 0 {
		return -1, -1
	}

	end := slices.IndexFunc(lines[top:], func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "╰") })
	if end < 0 {
		return -1, -1
	}

	return top, top + end
}

// rowProblems checks one row of a frame: its width, and that the scroll bar keeps a blank before it.
func rowProblems(row string, width int) []string {
	var problems []string

	if ansi.StringWidth(row) != width {
		problems = append(problems, "row is not as wide as the frame: "+row)
	}

	runes := []rune(row)
	for at := 1; at < len(runes); at++ {
		if runes[at] == '┃' && runes[at-1] != ' ' {
			problems = append(problems, "the scroll bar touches the text: "+row)
		}
	}

	return problems
}

func TestFrameProblems_FindsBrokenFrames(t *testing.T) {
	t.Parallel()

	bad := []string{
		"╭──────╮",
		"│ aaaa┃│",
		"│ text │",
		"│ help │",
		"╰──────╯",
	}

	if got := frameProblems(bad); len(got) != 2 {
		t.Errorf("frameProblems(bad) = %q, want the touching bar and the missing blank row", got)
	}
}
