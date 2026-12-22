package pigtodo

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
)

func TestTodoBody_OrdersByStatus(t *testing.T) {
	t.Parallel()

	rows := todoBody(nil, args(todo("later", pending), todo("now", inProgress), todo("done", completed)), cards.Result{})
	if len(rows) != 3 || !strings.HasSuffix(rows[0], "done") || !strings.HasSuffix(rows[1], "nowing") ||
		!strings.HasSuffix(rows[2], "later") {
		t.Errorf("rows = %q", rows)
	}
}

func TestPill_DropsTheTaskWhenNarrow(t *testing.T) {
	t.Parallel()

	l := list{Items: []item{{Content: "write the tests", Status: inProgress}}}

	if got := pill(nil, l, 60); !strings.Contains(got, "To-Do 0/1") || !strings.Contains(got, "write the tests") {
		t.Errorf("pill = %q", got)
	}

	if got := pill(nil, l, minPill-12); got != "To-Do 0/1" {
		t.Errorf("narrow pill = %q", got)
	}
}

func TestGlyph_DiffersByStatus(t *testing.T) {
	t.Parallel()

	if glyph(completed) == glyph(pending) || glyph(inProgress) == glyph(pending) {
		t.Error("each status needs its own glyph")
	}
}
