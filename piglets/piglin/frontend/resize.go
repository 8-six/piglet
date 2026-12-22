package frontend

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/charmbracelet/x/term"
)

// terminalSize reads the controlling terminal's size; ok is false when it has none.
func terminalSize() (columns, rows int, ok bool) {
	columns, rows, err := term.GetSize(uintptr(syscall.Stdout))

	return columns, rows, err == nil && columns > 0 && rows > 0
}

func (s *session) watchResize() func() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGWINCH)

	done := make(chan struct{})

	go func() {
		for {
			select {
			case <-done:
				return
			case <-signals:
				s.mu.Lock()
				if s.refreshSize() {
					_ = s.paint() // a failed repaint is retried by the next one
				}
				s.mu.Unlock()
			}
		}
	}()

	return func() {
		signal.Stop(signals)
		close(done)
	}
}

// refreshSize reports whether the terminal changed size, and drops the painted rows when it did.
func (s *session) refreshSize() bool {
	columns, rows, ok := terminalSize()
	if !ok || (columns == s.columns && rows == s.rows) {
		return false
	}

	s.columns, s.rows = columns, rows
	s.painted = nil
	s.mouse.clearSelection()
	s.clearHover()

	return true
}
