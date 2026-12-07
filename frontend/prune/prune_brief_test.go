package prune

import "testing"

func TestBrief(t *testing.T) {
	on := Data{Enabled: true, Applied: Applied{LastRequest: 2400}, Pending: Pending{Tokens: 800}}

	if got, want := on.Brief(), "Prune saved 2.4k · 800 pending"; got != want {
		t.Errorf("Brief = %q, want %q", got, want)
	}

	if got := (Data{Enabled: true, Paused: true}).Brief(); got != "Prune paused" {
		t.Errorf("paused Brief = %q", got)
	}
}
