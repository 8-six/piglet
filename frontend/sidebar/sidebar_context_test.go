package sidebar

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/prune"
	"github.com/8-six/pig-crush/frontend/style"
)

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

func TestContextRowsShowPercentFiguresAndAWarningAboveTheLimit(t *testing.T) {
	usage := fe.ContextUsage{Percent: 50, Tokens: 64000, ContextWindow: 128000}

	calm := plain(contextRows(palette(), usage, 40, "", false))
	for _, part := range []string{"CONTEXT", "50%", "64k/128k"} {
		if !strings.Contains(calm[0], part) {
			t.Errorf("calm header = %q, want %q", calm[0], part)
		}
	}

	if strings.Contains(calm[0], style.WarningIcon) {
		t.Errorf("a calm context shows the warning: %q", calm[0])
	}

	hot := plain(contextRows(palette(), fe.ContextUsage{Percent: 85, Tokens: 1, ContextWindow: 2}, 40, "", false))
	if !strings.Contains(hot[0], style.WarningIcon) {
		t.Errorf("a context over %d%% shows no warning: %q", warnPercent, hot[0])
	}

	if ansi.StringWidth(calm[0]) != 40 || ansi.StringWidth(calm[1]) != 40 {
		t.Errorf("rows are not as wide as the sidebar: %q", calm)
	}
}

func TestContextFiguresMarkPredictionsAndUnknownUsage(t *testing.T) {
	percent, figures, fill := contextFigures(fe.ContextUsage{Percent: 12.6, Tokens: 1500, ContextWindow: 10000}, true)
	if percent != "~12%" || !strings.HasPrefix(figures, "~") || fill != 12.6 {
		t.Errorf("guess = %q, %q, %v", percent, figures, fill)
	}

	percent, figures, fill = contextFigures(fe.ContextUsage{Unknown: true}, false)
	if percent != dash || figures != "" || fill != 0 {
		t.Errorf("unknown = %q, %q, %v", percent, figures, fill)
	}
}

func TestContextBlockSpotsCoverTheHeaderBarAndPruneLine(t *testing.T) {
	f := fe.Footer{ContextUsage: fe.ContextUsage{Percent: 10, ContextWindow: 100, Tokens: 10}}

	rows, spots := contextBlock(palette(), f, 30, usageOptions{})
	if len(rows) != 2 || len(spots) != 2 || spots[0].line != 0 || spots[1].line != 1 {
		t.Errorf("rows %d spots %+v, want the header and the bar", len(rows), spots)
	}

	rows, spots = contextBlock(palette(), f, 30, usageOptions{prune: &prune.Data{Enabled: true}})
	if len(rows) != 3 || len(spots) != 3 || spots[2].line != 2 {
		t.Errorf("with pruning: rows %d spots %+v", len(rows), spots)
	}

	if got := plain(rows)[2]; !strings.HasPrefix(got, "Prune") {
		t.Errorf("prune row = %q", got)
	}

	rows, spots = contextBlock(palette(), f, 30, usageOptions{card: true})
	if len(rows) != 1 || len(spots) != 1 {
		t.Errorf("card: rows %d spots %+v, want one row and one spot", len(rows), spots)
	}
}

func TestPruneRowWarnsWhilePaused(t *testing.T) {
	p := palette()
	p[style.Warning] = "#00ff00"

	if row := pruneRow(p, prune.Data{Enabled: true, Paused: true}, 30); !strings.Contains(row, "38;2;0;255;0") {
		t.Errorf("a paused prune row is not in the warning colour: %q", row)
	}

	if row := pruneRow(p, prune.Data{Enabled: true}, 30); strings.Contains(row, "38;2;0;255;0") {
		t.Errorf("a running prune row is in the warning colour: %q", row)
	}
}

func TestCardContextFallsBackWithoutRoomForABar(t *testing.T) {
	u := fe.ContextUsage{Percent: 50, Tokens: 5, ContextWindow: 10}

	if got := plain([]string{cardContext(palette(), u, 60, "", false)})[0]; !strings.Contains(got, "█") {
		t.Errorf("wide card = %q, want a bar", got)
	}

	if got := plain([]string{cardContext(palette(), u, 14, "", false)})[0]; strings.Contains(got, "█") {
		t.Errorf("narrow card = %q, want no bar", got)
	}
}
