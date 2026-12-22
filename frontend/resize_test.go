package frontend

import "testing"

func TestRefreshSize_KeepsTheSizeWithoutATerminal(t *testing.T) {
	if _, _, ok := terminalSize(); ok {
		t.Skip("standard output is a terminal")
	}

	s := &session{columns: 7, rows: 3}
	if s.refreshSize() || s.columns != 7 || s.rows != 3 {
		t.Errorf("size = %dx%d", s.columns, s.rows)
	}

	s.watchResize()()
}
