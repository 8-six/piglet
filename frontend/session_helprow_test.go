package frontend

import (
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/modelpicker"
	"github.com/8-six/pig-crush/frontend/quota"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestQuotaChipColorsOnlyTheNearestWindow(t *testing.T) {
	s := session{palette: style.Palette{
		style.FgMostSubtle: "#111111", style.FgBase: "#ffffff",
		style.Warning: "#222222", style.Error: "#333333",
	}}
	off := false
	s.live.cfg.QuotaChipResets = &off
	now := time.Unix(1_000_000, 0)
	q := &quota.Data{Provider: "p", Windows: []quota.Window{{Label: "5h", Used: 75}, {Label: "7d", Used: 93}}}

	got := s.paintQuotaChip(q, "quota", now)
	if !strings.Contains(got, s.palette.Fg(style.FgMostSubtle, "5h 75%")) ||
		!strings.Contains(got, s.palette.Fg(style.Error, "7d 93%")) {
		t.Fatalf("quota colours = %q", got)
	}

	q.Windows[1].Used = 80

	got = s.paintQuotaChip(q, "quota", now)
	if !strings.Contains(got, s.palette.Fg(style.Warning, "7d 80%")) {
		t.Fatalf("warning = %q", got)
	}

	s.live.cfg.QuotaChipColour = &off

	got = s.paintQuotaChip(q, "quota", now)
	if !strings.Contains(got, s.palette.Fg(style.FgMostSubtle, "7d 80%")) {
		t.Fatalf("disabled = %q", got)
	}

	s.hot.SetHover("quota")

	if s.paintQuotaChip(q, "quota", now) == got {
		t.Fatal("hover did not change the chip")
	}
}

func TestQuotaChipShowsResetTimesByDefault(t *testing.T) {
	s := session{palette: style.Palette{style.FgMostSubtle: "#111111"}}
	now := time.Unix(1_000_000, 0)
	q := &quota.Data{Provider: "p", Windows: []quota.Window{{Label: "5h", Used: 5, ResetsAt: now.Add(time.Hour).Unix()}}}

	if got := s.paintQuotaChip(q, "quota", now); !strings.Contains(got, "5h 5% "+style.ResetIcon+"1h") {
		t.Fatalf("chip = %q, want the reset time", got)
	}
}

func TestHelpRowAtOneHundredColumnsKeepsCommandsWithALongModelLabel(t *testing.T) {
	s := session{compact: true, dock: nodes{{id: "editor", node: fe.Editor{}}}}
	s.live.state.Models = &modelpicker.List{
		Current: "test-faux/faux-1",
		Available: []modelpicker.Model{
			{Provider: "test-faux", ID: "faux-1", Name: "very-long-model-name-for-test"},
		},
	}
	foot := fe.Footer{Model: "test-faux/faux-1", ContextUsage: fe.ContextUsage{ContextWindow: 128000}}

	row := ansi.Strip(s.helpRow(foot, layout.Rect{W: 99}))
	if !strings.Contains(row, "ctrl+p commands") {
		t.Errorf("row = %q, want ctrl+p commands kept", row)
	}

	if strings.Contains(row, "ctrl+c clear") || strings.Contains(row, "ctrl+d quit") {
		t.Errorf("row = %q, want no ctrl+c clear or ctrl+d quit", row)
	}
}
