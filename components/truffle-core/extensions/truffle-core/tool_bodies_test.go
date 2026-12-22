package trufflecore

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
)

func TestReadBody_NumbersFromTheOffset(t *testing.T) {
	t.Parallel()

	rows := readBody(nil, map[string]any{"offset": 9.0}, cards.Result{Text: "a\nb\n\n[more lines]"})
	if strings.Join(rows, "|") != " 9  a|10  b|[more lines]" {
		t.Errorf("rows = %q", rows)
	}
}

func TestBashBody_ListsTheSteps(t *testing.T) {
	t.Parallel()

	rows := bashBody(nil, map[string]any{"command": "cd x && ls"}, cards.Result{})
	if len(rows) != 2 || !strings.Contains(rows[0], "Dir") || !strings.Contains(rows[1], "&&") {
		t.Errorf("rows = %q", rows)
	}
}

func TestSymbolBody_DrawsTheSymbolOverItsCode(t *testing.T) {
	t.Parallel()

	rows := symbolBody(nil, nil, cards.Result{Text: "function Run  a/b.go:3-4\n3\tfunc Run() {\n4\t}"})
	if strings.Join(rows, "|") != "function Run a/b.go|3  func Run() {|4  }" {
		t.Errorf("rows = %q", rows)
	}
}

func TestDiagnosticsBody_MarksEachProblem(t *testing.T) {
	t.Parallel()

	rows := diagnosticsBody(nil, nil, cards.Result{Text: "a.go\n  1:2 warning unused"})
	if len(rows) != 2 || !strings.HasSuffix(rows[1], "1:2 unused") {
		t.Errorf("rows = %q", rows)
	}
}
