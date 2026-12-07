package editor

import "testing"

func TestWordBoundaries(t *testing.T) {
	text := []rune("foo  bar.baz_1 qux")

	tests := []struct {
		name       string
		offset     int
		start, end int
	}{
		{name: "start of text", offset: 0, start: 0, end: 3},
		{name: "inside a word", offset: 2, start: 0, end: 3},
		{name: "after a word", offset: 3, start: 0, end: 8},
		{name: "after spaces", offset: 5, start: 0, end: 8},
		{name: "after punctuation", offset: 9, start: 8, end: 14},
		{name: "after word with underscore", offset: 14, start: 9, end: 18},
		{name: "end of text", offset: 18, start: 15, end: 18},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WordStart(text, tt.offset); got != tt.start {
				t.Errorf("WordStart(%d) = %d, want %d", tt.offset, got, tt.start)
			}

			if got := WordEnd(text, tt.offset); got != tt.end {
				t.Errorf("WordEnd(%d) = %d, want %d", tt.offset, got, tt.end)
			}
		})
	}
}
