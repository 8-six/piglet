package subagent

import "testing"

func TestRun_Promote(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		status     Status
		background bool
		want       bool
	}{
		{name: "running in front", status: Running, want: true},
		{name: "queued in front", status: Queued, want: true},
		{name: "already in the background", status: Running, background: true},
		{name: "finished", status: Done},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			run := &Run{status: tt.status, Background: tt.background, moved: make(chan struct{})}

			if got := run.Promote(); got != tt.want {
				t.Fatalf("Promote() = %v, want %v", got, tt.want)
			}

			if got := isClosed(run.Moved()); got != tt.want {
				t.Fatalf("Moved() closed = %v, want %v", got, tt.want)
			}

			if got := run.Snapshot().Background; got != (tt.want || tt.background) {
				t.Fatalf("Background = %v after Promote", got)
			}

			if run.Promote() {
				t.Fatal("a second Promote moved the run again")
			}
		})
	}
}

// isClosed reports whether ch is closed, without waiting.
func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
