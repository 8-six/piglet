package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/style"
)

func TestPutBlocks_MasksWhatLiesUnder(t *testing.T) {
	s, _ := testSession(t)
	s.vgeo.area.Y = 10
	s.hot.Add(hotTarget{ID: "card:a", From: 0, To: 5})

	grid := make([][]segment, 12)
	list := &dialog.ListHit{Rows: []string{"0"}}
	s.putBlocks(grid, []dialog.Block{{Lines: []string{"abc"}, Y: 30, List: list, Tabs: [][2]int{{0, 0}, {1, 3}}}})

	if s.hot.At(0, 1) != "" || s.mouse.blocks[0].Y != 9 {
		t.Errorf("block at %d", s.mouse.blocks[0].Y)
	}

	if s.hot.At(9, 0) != hotID(kindRow, "0") || s.hot.At(9, 1) != hotID(kindTab, "1") || len(grid[9]) != 1 {
		t.Errorf("targets = %+v", s.hot.targets)
	}
}

func TestDialogArea_StaysAboveTheBox(t *testing.T) {
	s, _ := testSession(t)
	s.vgeo.composer.Y = 20

	if got := s.dialogArea().Rows; got != 20 {
		t.Errorf("rows = %d", got)
	}

	s.vgeo.composer.Y = 17 // 24 rows with the composer at its least height

	if got := s.dialogArea().Rows; got != s.rows {
		t.Errorf("small screen rows = %d", got)
	}

	s.overlay.apply(fe.Op{Kind: fe.Insert, ID: "o", Node: fe.Overlay{Lines: []string{"x"}}})

	if got := s.overlayBlocks(); len(got) != 1 || got[0].Node != "o" || s.pruneAging() {
		t.Errorf("blocks = %+v", got)
	}
}

func TestOverlays_TakeAShortTerminalWhole(t *testing.T) {
	for name, open := range map[string]func(*session){
		"Settings": (*session).openSettings,
		"Keybinds": (*session).openKeybinds,
		"Commands": (*session).openCommands,
		"Context":  (*session).openContext,
		"Quota":    (*session).openQuota,
		"Agents":   (*session).openAgents,
		"Select model": func(s *session) {
			withModels(s)
			s.openChooser(modelpicker.PickModel)
		},
	} {
		s, _ := testSession(t)
		s.columns, s.rows = 60, 15
		open(s)
		_ = s.paint()

		text := ansi.Strip(strings.Join(s.painted, "\n"))
		if strings.Contains(text, "mode default") || strings.Count(text, style.FrameTopLeft) != 1 ||
			strings.Count(text, "╰") != 1 || !strings.Contains(text, name) || !strings.Contains(text, "esc ") {
			t.Errorf("%s at 60x15:\n%s", name, text)
		}
	}
}

func TestSettings_ListSeveralRowsAt60x15(t *testing.T) {
	s, _ := testSession(t)
	s.columns, s.rows = 60, 15
	s.openSettings()

	block := s.settingsBlock(localSettingsID, s.localSettingsNode())
	if len(block.Lines) > 15 || len(block.List.Rows) < 3 {
		t.Errorf("%d options:\n%s", len(block.List.Rows), ansi.Strip(strings.Join(block.Lines, "\n")))
	}
}

func TestFloatAt_AComposerThatWouldBeHalfCoveredGoes(t *testing.T) {
	s, _ := testSession(t)
	s.rows = 24
	s.vgeo.area.Y = 17

	for lines, kept := range map[int]bool{16: true, 20: false} {
		grid := make([][]segment, 24)
		grid[18] = []segment{{text: "composer"}}

		if y := s.floatAt(grid, dialog.Block{Y: 3, Lines: make([]string, lines)}); y != 1 || (grid[18] != nil) != kept {
			t.Errorf("%d lines start at %d, the composer shows: %t", lines, y, grid[18] != nil)
		}
	}
}

func TestCover_KeepsWideTextInItsCells(t *testing.T) {
	text := strings.Repeat("🎉", 8)

	for column := range 12 {
		for _, seg := range cover([]segment{{text: text}}, column, "[dlg]", 40) {
			if end := seg.column + ansi.StringWidth(seg.text); seg.column < column && end > column ||
				seg.column > column && end > ansi.StringWidth(text) {
				t.Errorf("at %d: %q covers %d to %d", column, ansi.Strip(seg.text), seg.column, end)
			}
		}
	}
}

func TestFloatAt_APassiveOverlayLeavesThePage(t *testing.T) {
	s, _ := testSession(t)
	s.rows = 15
	s.vgeo.area.Y = 9

	grid := make([][]segment, 15)
	grid[10] = []segment{{text: "composer"}}

	block := dialog.Overlay(s.raised, s.colors.raised, fe.Overlay{Lines: []string{"hint"}, NonCapturing: true},
		s.dialogArea())

	if s.floatAt(grid, block); grid[10] == nil {
		t.Error("the composer is gone")
	}
}
