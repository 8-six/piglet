package frontend

import "testing"

func TestTerminalSizeIsPositiveWhenKnown(t *testing.T) {
	// Under go test stdout is usually not a terminal; either way a reported size is a real one.
	columns, rows, ok := terminalSize()
	if ok && (columns <= 0 || rows <= 0) {
		t.Errorf("terminalSize = %d×%d, ok", columns, rows)
	}
}
