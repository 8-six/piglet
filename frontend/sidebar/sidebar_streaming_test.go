package sidebar

import (
	"strings"
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestStreamingApplyAddsTheMessageInFlight(t *testing.T) {
	foot := fe.Footer{ContextUsage: fe.ContextUsage{Tokens: 1000, Percent: 10, ContextWindow: 10000}}
	stats := &Stats{Speeds: []float64{20}, Out: 50, CacheRead: 900, NewInput: 100}

	got, next := (&Streaming{Out: 500, Speed: 40, CacheRead: 100}).Apply(foot, stats)

	if got.ContextUsage.Tokens != 1500 || got.ContextUsage.Percent != 15 {
		t.Errorf("context = %+v, want 1500 tokens at 15%%", got.ContextUsage)
	}

	if next.Out != 550 || next.CacheRead != 1000 || len(next.Speeds) != 2 || next.Speeds[1] != 40 {
		t.Errorf("stats = %+v", next)
	}

	if len(stats.Speeds) != 1 || stats.Out != 50 {
		t.Errorf("Apply changed the stats it was given: %+v", stats)
	}
}

func TestStreamingApplyWithNothingStreaming(t *testing.T) {
	foot := fe.Footer{ContextUsage: fe.ContextUsage{Tokens: 1000, Percent: 10, ContextWindow: 10000}}

	for _, g := range []*Streaming{nil, {}} {
		got, next := g.Apply(foot, nil)
		if got.ContextUsage != foot.ContextUsage || next != nil {
			t.Errorf("Apply(%v) changed the figures", g)
		}
	}
}

func TestPredictionsCarryATildeUntilCorrected(t *testing.T) {
	foot := fe.Footer{ContextUsage: fe.ContextUsage{Tokens: 1000, Percent: 10, ContextWindow: 10000}}
	now := time.Unix(1000, 0)

	tests := []struct {
		name   string
		stream *Streaming
		tilde  bool
	}{
		{"predicted", &Streaming{Out: 500, Speed: 40, Guess: true}, true},
		{"counted by the provider", &Streaming{Out: 500, Speed: 40}, false},
		{"nothing streams", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, stats := tt.stream.Apply(foot, nil)
			text := strings.Join(plain(usageRowsOf(f, stats, now, tt.stream.Guessed())), "\n")

			if got := strings.Contains(text, "~"); got != tt.tilde {
				t.Errorf("tilde = %v, want %v\n%s", got, tt.tilde, text)
			}
		})
	}
}

func usageRowsOf(f fe.Footer, stats *Stats, now time.Time, guess bool) []string {
	rows, _ := usageRows(palette(), f, stats, now, 40, usageOptions{guess: guess})

	for i, row := range rows {
		rows[i] = ansi.Strip(row)
	}

	return rows
}
