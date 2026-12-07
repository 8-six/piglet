package frontend

import (
	"slices"
	"testing"

	"github.com/8-six/pig-crush/frontend/layout"
)

func mouseTestRect() layout.Rect { return layout.Rect{X: 2, Y: 1, W: 10, H: 3} }

func TestSpans(t *testing.T) {
	tests := []struct {
		name string
		a, b mousePoint
		want []mouseSpan
	}{
		{name: "one row", a: mousePoint{1, 3}, b: mousePoint{1, 5}, want: []mouseSpan{{1, 3, 6}}},
		{name: "backwards", a: mousePoint{1, 5}, b: mousePoint{1, 3}, want: []mouseSpan{{1, 3, 6}}},
		{name: "three rows", a: mousePoint{1, 6}, b: mousePoint{3, 4}, want: []mouseSpan{{1, 6, 12}, {2, 2, 12}, {3, 2, 5}}},
		{name: "upwards", a: mousePoint{3, 4}, b: mousePoint{1, 6}, want: []mouseSpan{{1, 6, 12}, {2, 2, 12}, {3, 2, 5}}},
		{
			name: "clamped into the pane", a: mousePoint{0, 0}, b: mousePoint{9, 99},
			want: []mouseSpan{{1, 2, 12}, {2, 2, 12}, {3, 2, 12}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mouseSpans(mouseTestRect(), tt.a, tt.b); !slices.Equal(got, tt.want) {
				t.Errorf("Spans = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestText(t *testing.T) {
	rows := []string{"\x1b[1mhello\x1b[0m world", "\u6f22\u5b57 ok  ", ""}

	tests := []struct {
		name  string
		spans []mouseSpan
		want  string
	}{
		{name: "ansi stripped", spans: []mouseSpan{{1, 2, 7}}, want: "hello"},
		{name: "partial word", spans: []mouseSpan{{1, 3, 5}}, want: "el"},
		{name: "spans two rows", spans: []mouseSpan{{1, 8, 12}, {2, 2, 6}}, want: "worl\n\u6f22\u5b57"},
		{name: "wide rune cut in half is kept whole", spans: []mouseSpan{{2, 3, 4}}, want: "\u6f22"},
		{name: "trailing spaces trimmed", spans: []mouseSpan{{2, 2, 12}}, want: "\u6f22\u5b57 ok"},
		{name: "past the rows", spans: []mouseSpan{{3, 2, 12}}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mouseText(rows, mouseTestRect(), tt.spans); got != tt.want {
				t.Errorf("Text = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHighlight(t *testing.T) {
	wrap := func(s string) string { return "<" + s + ">" }

	tests := []struct {
		name string
		line string
		span mouseSpan
		want string
	}{
		{name: "middle", line: "hello world", span: mouseSpan{1, 5, 8}, want: "hel<lo >\x1b[0mworld"},
		{
			name: "keeps styles outside", line: "\x1b[1mhello\x1b[0m", span: mouseSpan{1, 4, 6},
			want: "\x1b[1mhe\x1b[0m<ll>\x1b[0m\x1b[1mo\x1b[0m",
		},
		{name: "beyond the text", line: "hi", span: mouseSpan{1, 10, 12}, want: "hi"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mouseHighlight(tt.line, 2, tt.span, wrap)
			if got != tt.want {
				t.Errorf("Highlight = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWordAndLine(t *testing.T) {
	tests := []struct {
		name         string
		line         string
		column       int
		wantFrom, to int
	}{
		{name: "word", line: "Run: bash long output", column: 12, wantFrom: 10, to: 14},
		{name: "path stays whole", line: "cat /tmp/a-b.txt now", column: 8, wantFrom: 4, to: 16},
		{name: "punctuation is its own run", line: "Run: x", column: 3, wantFrom: 3, to: 4},
		{name: "wide runes", line: "\u6f22\u5b57 ok", column: 1, wantFrom: 0, to: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, to, ok := mouseWordAt(tt.line, tt.column)
			if !ok || from != tt.wantFrom || to != tt.to {
				t.Errorf("WordAt = %d,%d,%v want %d,%d", from, to, ok, tt.wantFrom, tt.to)
			}
		})
	}

	if from, to, ok := mouseLineAt("   padded text   "); !ok || from != 3 || to != 14 {
		t.Errorf("LineAt = %d,%d,%v", from, to, ok)
	}

	if _, _, ok := mouseLineAt("    "); ok {
		t.Error("LineAt of blanks must not select")
	}
}
