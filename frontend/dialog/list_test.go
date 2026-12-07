package dialog

import (
	"testing"
)

func TestStep(t *testing.T) {
	tests := []struct {
		name  string
		total int
		at    int
		cmd   Command
		want  int
	}{
		{"empty", 0, -1, CmdDown, -1},
		{"down", 5, 1, CmdDown, 2},
		{"down wraps", 5, 4, CmdDown, 0},
		{"up wraps", 5, 0, CmdUp, 4},
		{"up from nothing", 5, -1, CmdUp, 4},
		{"down from nothing", 5, -1, CmdDown, 0},
		{"page down clamps", 25, 20, CmdPageDown, 24},
		{"page up clamps", 25, 3, CmdPageUp, 0},
		{"page down", 25, 2, CmdPageDown, 12},
		{"home", 25, 9, CmdTop, 0},
		{"end", 25, 9, CmdBottom, 24},
		{"stale index", 3, 7, CmdDown, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Step(tt.total, tt.at, tt.cmd); got != tt.want {
				t.Errorf("Step(%d, %d) = %d, want %d", tt.total, tt.at, got, tt.want)
			}
		})
	}
}

func TestStepOverSkipsHeadersInTheMoveDirection(t *testing.T) {
	headers := map[int]bool{0: true, 3: true}
	header := func(i int) bool { return headers[i] }

	tests := []struct {
		name string
		at   int
		cmd  Command
		want int
	}{
		{name: "down past a header", at: 2, cmd: CmdDown, want: 4},
		{name: "up past a header", at: 4, cmd: CmdUp, want: 2},
		{name: "top lands below the first header", at: 4, cmd: CmdTop, want: 1},
		{name: "up from the first row wraps past the top header", at: 1, cmd: CmdUp, want: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StepOver(6, tt.at, tt.cmd, header); got != tt.want {
				t.Errorf("StepOver = %d, want %d", got, tt.want)
			}
		})
	}

	if got := StepOver(2, 0, CmdDown, func(int) bool { return true }); got != -1 {
		t.Errorf("all headers: %d, want -1", got)
	}
}
