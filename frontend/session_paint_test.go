package frontend

import (
	"testing"
)

func TestJoinRowsPlacesSegmentsAtTheirColumns(t *testing.T) {
	rows := joinRows([][]segment{{{column: 0, text: "a"}, {column: 4, text: "b"}}, nil})

	if rows[0] != "\x1b[2K\x1b[1Ga\x1b[5Gb" || rows[1] != "\x1b[2K" {
		t.Errorf("joinRows = %q", rows)
	}
}
