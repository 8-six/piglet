package frontend

import (
	"syscall"

	"github.com/charmbracelet/x/term"
)

// terminalSize reads the controlling terminal's size; ok is false when it has none.
func terminalSize() (columns, rows int, ok bool) {
	columns, rows, err := term.GetSize(uintptr(syscall.Stdout))

	return columns, rows, err == nil && columns > 0 && rows > 0
}
