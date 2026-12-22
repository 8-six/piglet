package frontend

import (
	"testing"

	"github.com/8-six/truffle/frontend/layout"
)

func TestMouseRuns_WordsAndLines(t *testing.T) {
	if from, to, ok := mouseWordAt("go test ./a.go !", 10); !ok || from != 8 || to != 14 {
		t.Errorf("word = %d-%d", from, to)
	}

	if from, to, ok := mouseLineAt("  a b  "); !ok || from != 2 || to != 5 {
		t.Errorf("line = %d-%d", from, to)
	}

	_, _, word := mouseWordAt("a", 5)
	_, _, line := mouseLineAt("   ")

	if word || line {
		t.Error("nothing was selected")
	}
}

func TestMouseText_SnapsToWholeCells(t *testing.T) {
	rect := layout.Rect{X: 0, Y: 0, W: 6, H: 2}
	spans := mouseSpans(rect, mousePoint{Row: 1, Col: 1}, mousePoint{Row: 0, Col: 2})

	if got := mouseText([]string{"ab✅d", "ef"}, rect, spans); got != "✅d\nef" {
		t.Errorf("text = %q", got)
	}

	if mouseSpans(layout.Rect{}, mousePoint{}, mousePoint{}) != nil {
		t.Error("an empty area has spans")
	}

	if mouseHighlight("abc", 0, mouseSpan{From: 9, To: 10}, nil) != "abc" {
		t.Error("an empty span changed the line")
	}
}
