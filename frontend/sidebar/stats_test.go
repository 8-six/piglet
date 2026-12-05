package sidebar

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestStatsJSONPinsTheExtensionFile(t *testing.T) {
	text := `{"stats":{"speeds":[19.7,30],"avg":25,"peak":30,"out":2700,"read":900,"write":5,"new":10,"endedAt":42}}`

	var live Live

	err := json.Unmarshal([]byte(text), &live)

	want := &Stats{
		Speeds: []float64{19.7, 30}, Avg: 25, Peak: 30, Out: 2700, CacheRead: 900, CacheWrite: 5, NewInput: 10,
		EndedAt: 42,
	}

	if err != nil || !reflect.DeepEqual(live.Stats, want) {
		t.Errorf("stats = %+v, %v; want %+v", live.Stats, err, want)
	}
}

func TestIdleText(t *testing.T) {
	tests := map[time.Duration]string{
		5 * time.Second: "5s", time.Minute: "1m", 3 * time.Hour: "3h", 49 * time.Hour: "2d", -time.Second: "0s",
	}

	for d, want := range tests {
		if got := idleText(d); got != want {
			t.Errorf("idleText(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestSparkline(t *testing.T) {
	tests := []struct {
		name    string
		samples []float64
		width   int
		want    string
	}{
		{"padded with the track", []float64{1, 4, 8}, 6, "░░░▂▅█"},
		{"trimmed to the width", []float64{1, 4, 8}, 2, "▅█"},
		{"flat", []float64{0, 0}, 5, "░░░▁▁"},
		{"empty is all track", nil, 4, "░░░░"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ansi.Strip(sparkline(palette(), tt.samples, tt.width)); got != tt.want {
				t.Errorf("sparkline = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUsageRows(t *testing.T) {
	now := time.Unix(1000, 0)
	foot := fe.Footer{ContextUsage: fe.ContextUsage{Tokens: 27600, Percent: 10, ContextWindow: 272000}}
	stats := &Stats{
		Speeds: []float64{19.7}, Avg: 56.2, Peak: 125, Out: 2700, CacheRead: 23_900_000, NewInput: 282_000, EndedAt: 940,
	}
	open := map[string]bool{"SPEED": true, "CACHE": true}

	tests := []struct {
		name  string
		foot  fe.Footer
		stats *Stats
		opt   usageOptions
		width int
		has   []string
		not   []string
	}{
		{
			name: "open", foot: foot, stats: stats, width: 30, opt: usageOptions{open: open},
			has: []string{
				"CONTEXT", "10%", "27.6k/272k", "SPEED", "19.7 tok/s", "avg 56.2", "peak 125", "out 2.7k", "CACHE",
				"98.83% hit", "read 23.9M", "new 282k", "write 0", "idle 1m",
			},
		},
		{
			name: "details fold by default", foot: foot, stats: stats, width: 30,
			has: []string{"19.7 tok/s", "98.83% hit"}, not: []string{"avg", "peak", "read", "idle"},
		},
		{
			name: "empty still shows everything", foot: fe.Footer{}, width: 30,
			has: []string{"CONTEXT", "—", "SPEED", "CACHE", "░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░"},
		},
		{
			name: "card is always open", foot: foot, stats: stats, width: 36, opt: usageOptions{card: true},
			has: []string{"CONTEXT", "10%", "27.6k/272k", "avg 56.2", "peak 125", "read 23.9M", "new 282k"},
			not: []string{"idle", "write"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, _ := usageRows(palette(), tt.foot, tt.stats, now, tt.width, tt.opt)
			checkRows(t, plain(rows), tt.width, tt.has, tt.not)
		})
	}
}

func checkRows(t *testing.T, rows []string, width int, has, not []string) {
	t.Helper()

	text := strings.Join(rows, "\n")

	for _, want := range has {
		if !strings.Contains(text, want) {
			t.Errorf("%q missing in:\n%s", want, text)
		}
	}

	for _, no := range not {
		if strings.Contains(text, no) {
			t.Errorf("%q shown in:\n%s", no, text)
		}
	}

	for _, row := range rows {
		if ansi.StringWidth(row) > width {
			t.Errorf("row %q is wider than %d", row, width)
		}
	}
}

func TestUsageColumnsStackWhenNarrow(t *testing.T) {
	stats := &Stats{Speeds: []float64{5}, CacheRead: 1}
	rows, _ := usageRows(palette(), fe.Footer{}, stats, time.Unix(0, 0), 16, usageOptions{})
	rows = plain(rows)

	for _, row := range rows {
		if strings.Contains(row, "SPEED") && strings.Contains(row, "CACHE") {
			t.Errorf("columns not stacked: %q", row)
		}
	}
}

func TestBarFillsProportionallyAndTurnsHot(t *testing.T) {
	if got := ansi.Strip(bar(palette(), 50, 10)); got != "█████░░░░░" {
		t.Errorf("bar = %q", got)
	}

	p := palette()
	p[style.Error] = "#00ff00"

	if hot := bar(p, 95, 10); !strings.Contains(hot, "38;2;0;255;0") {
		t.Errorf("hot bar not in the error colour: %q", hot)
	}

	if calm := bar(p, 50, 10); strings.Contains(calm, "38;2;0;255;0") {
		t.Errorf("calm bar in the error colour: %q", calm)
	}
}
