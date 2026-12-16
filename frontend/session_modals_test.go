package frontend

import (
	"fmt"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/checkpoints"
	"github.com/8-six/pig-crush/frontend/ctxwindow"
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/modelpicker"
	"github.com/8-six/pig-crush/frontend/quota"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestCoverPaintsOverTheSegmentsUnderIt(t *testing.T) {
	row := []segment{{column: 0, text: "abcdef"}, {column: 10, text: "xyz"}}

	got := cover(row, 2, "XY", 20)

	plain := map[int]string{}
	for _, seg := range got {
		plain[seg.column] = ansi.Strip(seg.text)
	}

	if plain[0] != "ab" || plain[2] != "XY" || plain[4] != "ef" || plain[10] != "xyz" {
		t.Errorf("cover = %v", plain)
	}
}

func TestCoverStopsAtTheScreenEdge(t *testing.T) {
	got := cover(nil, 8, "abcdef", 10)
	if text := ansi.Strip(got[len(got)-1].text); text != "ab" {
		t.Errorf("covered text = %q, want it cut at column 10", text)
	}
}

func TestEveryDialogStaysInTheChatColumn(t *testing.T) {
	for _, size := range []struct{ columns, rows int }{{140, 40}, {120, 30}} {
		t.Run(fmt.Sprintf("%dx%d", size.columns, size.rows), func(t *testing.T) {
			s := &session{columns: size.columns, rows: size.rows}
			s.env.Getenv = func(string) string { return "" }

			geo := layout.Compute(size.columns, size.rows, layout.EditorRows)
			area := s.dialogArea()

			if area.X != geo.Chat.X || area.W != geo.Chat.W || area.Rows != size.rows {
				t.Fatalf("dialog area = %+v, want chat column %d width %d on %d rows", area, geo.Chat.X, geo.Chat.W, size.rows)
			}

			for name, block := range dialogsFor(s) {
				width := blockWidth(block)
				if width > geo.Chat.W || block.X < geo.Chat.X || block.X+width > geo.Chat.Right() {
					t.Errorf("%s: x %d width %d outside chat %d..%d", name, block.X, width, geo.Chat.X, geo.Chat.Right())
				}
			}
		})
	}
}

func TestDialogWiderThanChatTakesTheWholeChatWidth(t *testing.T) {
	area := dialog.Area{X: 1, W: 40, Rows: 30}

	var modal dialog.Modal

	wide := []struct {
		name  string
		block dialog.Block
	}{
		{"commands", modal.Choose(nil, "commands", dialog.Choice{
			Title: "Commands", Rows: []dialog.Row{{Title: "a long command row that is wider than the chat"}},
		}, area)},
		{"selector", modal.Selector(nil, "selector", fe.Selector{
			Title: "Select model",
			Items: []fe.SelectorItem{{ID: "a", Label: "a very long model label that is wider than the chat"}},
		}, area)},
		{"overlay", dialog.Overlay(nil, fe.Overlay{
			Lines: []string{"a very long overlay line that is wider than the chat"}, Width: 50,
		}, area)},
	}

	for _, tt := range wide {
		width := blockWidth(tt.block)
		if tt.block.X != area.X || width != area.W {
			t.Errorf("%s: x %d width %d, want x %d width %d", tt.name, tt.block.X, width, area.X, area.W)
		}
	}
}

// dialogsFor draws every dialog the session can show, in the session's chat column.
func dialogsFor(s *session) map[string]dialog.Block {
	blocks := map[string]dialog.Block{}

	viewers := []struct {
		name string
		kind viewerKind
	}{
		{"skill", viewerSkill},
		{"keys", viewerKeys},
		{"context", viewerContext},
		{"quota", viewerQuota},
		{"checkpoints", viewerCheckpoints},
		{"agents", viewerAgents},
		{"pruned", viewerPruned},
		{"todo", viewerTodo},
		{"sessions", viewerSessions},
		{"report", viewerReport},
	}

	for _, viewer := range viewers {
		v, ok := s.viewerOf(viewer.kind)
		if !ok {
			continue
		}

		blocks[viewer.name] = v.Render()
	}

	for _, kind := range []string{modelpicker.PickModel, modelpicker.PickThinking, palettePick} {
		s.choose = chooser{open: true, kind: kind}
		blocks[kind] = s.chooserBlock()
	}

	blocks["settings"] = s.settingsBlock(localSettingsID, s.localSettingsNode())
	blocks["selector"] = s.modal.Selector(s.palette, "selector", fe.Selector{
		Title: "Select model", Items: []fe.SelectorItem{{ID: "a", Label: "alpha"}},
	}, s.dialogArea())

	anchored := fe.Overlay{NonCapturing: true, Anchor: "bottom-right", Lines: []string{"question"}, Width: 10}
	s.overlay = nodes{
		{id: "framed", node: fe.Overlay{Lines: []string{"pick one"}, Width: 20}},
		{id: "anchored", node: anchored},
	}

	for i, block := range s.overlayBlocks() {
		blocks["overlay"+fmt.Sprint(i, block.Node)] = block
	}

	return blocks
}

func TestEmptyStateLinesWrapAtSixtyColumns(t *testing.T) {
	area := dialog.Area{W: 82, Rows: 40}
	if width, _ := dialog.Size(area); width-dialog.BorderCells-2-1 != 60 {
		t.Fatalf("area width %d gives %d text cells, want 60", area.W, width-dialog.BorderCells-2-1)
	}

	none := style.Palette{}
	offView := &checkpoints.View{}
	emptyView := &checkpoints.View{Data: checkpoints.Data{Enabled: true, Tools: []string{"edit"}}}
	quotaView := &quota.View{}
	contextView := &ctxwindow.View{}

	cases := []struct {
		name, want string
		block      dialog.Block
	}{
		{
			"checkpoints off",
			"Checkpoints are off, or crush-checkpoints did not report. Turn them on in the Checkpoints page of /settings.",
			offView.Render(none, area, -1),
		},
		{
			"no checkpoints",
			"No checkpoints yet. Each file the agent edits or writes is kept here, per prompt, before it changes.",
			emptyView.Render(none, area, -1),
		},
		{
			"quota",
			"No quota data yet. Turn on a provider's fetch in the Crush settings, " +
				"or install an extension that publishes it.",
			quotaView.Render(none, area, -1),
		},
		{
			"context", "No context data yet. The crush extension writes it after the first turn.",
			contextView.Render(none, area, -1),
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) { checkWrappedMessage(t, tt.block, tt.want) })
	}
}

// checkWrappedMessage checks the rows of the empty-state message in block: each at most 60 cells, all words whole.
func checkWrappedMessage(t *testing.T, block dialog.Block, want string) {
	t.Helper()

	var got []string

	for _, line := range block.Lines {
		text := strings.Trim(strings.TrimSpace(ansi.Strip(line)), style.FrameVertical+" ")
		if text == "" || !strings.Contains(want, text) {
			continue
		}

		if width := ansi.StringWidth(text); width > 60 {
			t.Errorf("row is %d cells: %q", width, text)
		}

		got = append(got, text)
	}

	if len(got) < 2 {
		t.Fatalf("message wrapped to %d rows: %q", len(got), got)
	}

	if joined := strings.Join(strings.Fields(strings.Join(got, " ")), " "); joined != want {
		t.Errorf("wrapped message = %q, want %q", joined, want)
	}
}
