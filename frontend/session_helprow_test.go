package frontend

import (
	"strings"
	"testing"
	"time"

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
