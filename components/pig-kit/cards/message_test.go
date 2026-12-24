package cards

import (
	"slices"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

func TestMessage_IndentsTheBodyUnderTheMark(t *testing.T) {
	t.Parallel()

	m := Message{Token: rowtext.TokenError, Name: "bash job", Target: "j1", Detail: "exit 2", Body: []string{"out"}}

	if got := m.Rows(nil, 40); !slices.Equal(got, []string{"✗ bash job  j1  exit 2", "    out"}) {
		t.Errorf("rows = %q", got)
	}

	m.Target = ""
	if got := m.Rows(nil, 40)[0]; got != "✗ bash job  exit 2" {
		t.Errorf("without a target = %q", got)
	}
}

func TestMessage_CutsTheHeaderToTheScreen(t *testing.T) {
	t.Parallel()

	m := Message{Name: "subagent", Target: "a long target that does not fit", Detail: "done"}

	for _, width := range []int{8, 14, 24, 40} {
		if got := m.Rows(nil, width)[0]; rowtext.Visible(got) > max(width, rowtext.Visible("✓ subagent")) {
			t.Errorf("width %d: %q", width, got)
		}
	}
}

func TestPathRows_KeepsTheEndUntilTheCardOpens(t *testing.T) {
	t.Parallel()

	const path = "/home/me/agent/jobs/c5f1.log"

	if got := PathRows(path, 12+bodyIndent, false); !slices.Equal(got, []string{"…/c5f1.log"}) {
		t.Errorf("closed = %q", got)
	}

	if got := PathRows(path, 60, false); !slices.Equal(got, []string{path}) {
		t.Errorf("a path that fits = %q", got)
	}

	if got := strings.Join(PathRows(path, 12+bodyIndent, true), ""); got != path {
		t.Errorf("open = %q", got)
	}
}
