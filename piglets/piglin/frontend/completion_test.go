package frontend

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/style"
)

// withCompletion opens a completion list for query with item number selected highlighted.
func withCompletion(s *session, query string, selected int, items ...fe.SelectorItem) {
	n := fe.Selector{Query: query, Items: items, Selected: items[selected].ID}
	s.dock.apply(asCompletion(fe.Op{Kind: fe.Insert, ID: completionID, Index: len(s.dock), Node: n}))
}

func commandItems(count int) []fe.SelectorItem {
	items := make([]fe.SelectorItem, count)
	for i := range items {
		name := "command" + strconv.Itoa(i)
		items[i] = fe.SelectorItem{ID: name, Label: name, Detail: strings.Repeat("what it does ", 30)}
	}

	return items
}

func popupRows(s *session) []string {
	var rows []string

	for _, row := range s.compose() {
		if plain := ansi.Strip(row); strings.Contains(plain, "command") && !strings.Contains(plain, "/       commands") {
			rows = append(rows, strings.TrimRight(plain, " "))
		}
	}

	return rows
}

func TestCompletion_DrawsAWindowAroundTheHighlight(t *testing.T) {
	s, _ := testSession(t)
	withEditor(s, "/")
	withCompletion(s, "/", 10, commandItems(20)...)

	rows := popupRows(s)
	if len(rows) != 7 || !strings.Contains(rows[3], icon.Cursor.String()+"command10  what") {
		t.Fatalf("rows = %q", rows)
	}

	for _, row := range rows {
		if !strings.HasSuffix(row, "… "+style.FrameVertical) || ansi.StringWidth(row) > s.columns-1 {
			t.Errorf("the description leaves the box or lacks the ellipsis: %q", row)
		}
	}

	if screen := ansi.Strip(strings.Join(s.compose(), "\n")); !strings.Contains(screen, "11 of 20") {
		t.Errorf("no counter in\n%s", screen)
	}
}

func TestCompletion_IsNoDialog(t *testing.T) {
	s, _ := testSession(t)
	withEditor(s, "/")
	withCompletion(s, "/", 0, commandItems(2)...)

	if _, _, open := s.pickerNode(); open {
		t.Error("the completion list took the keys of a dialog")
	}
}

func TestCompletion_ClickChoosesAndWheelMoves(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "/")
	withCompletion(s, "/", 1, commandItems(3)...)
	s.compose()

	target := s.hot.targets[slices.IndexFunc(s.hot.targets, func(at hotTarget) bool {
		return at.ID == hotID(kindCompletion, "command2")
	})]
	at := mousePoint{Row: target.Row, Col: target.From + 1}

	if !s.press(at) {
		t.Fatal("the press did nothing")
	}

	s.completionWheel(5)
	s.completionWheel(-1)

	want := []fe.Action{
		{Node: completionID, Kind: fe.Choose, Item: "command2"},
		{Node: completionID, Kind: fe.Highlight, Item: "command2"},
		{Node: completionID, Kind: fe.Highlight, Item: "command0"},
	}
	if !slices.Equal(h.acts, want) {
		t.Errorf("acts = %v", h.acts)
	}

	if p, ok := s.paneAt(at); !ok || p.id.kind != paneCompletion {
		t.Errorf("pane = %+v", p.id)
	}
}

func TestCompletion_ClickOnOurCommandOpensIt(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "/hot")
	withCompletion(s, "/hot", 0, fe.SelectorItem{ID: "0", Label: "hotkeys"})
	s.compose()

	target := s.hot.targets[len(s.hot.targets)-1]
	if !s.completionClick(mousePoint{Row: target.Row, Col: target.From}) || s.viewer != viewerKeys || len(h.edits) != 1 {
		t.Errorf("viewer %v, edits %v", s.viewer, h.edits)
	}
}

func TestCompletionRow_SaysPiglinAndTheWordsOfTheKit(t *testing.T) {
	s, _ := testSession(t)

	for detail, want := range map[string]string{
		"Quit pig": "Quit piglin", "<level> — Set thinking level": "Set the reasoning effort", "Show it": "Show it",
	} {
		row := ansi.Strip(s.completionRow(completion{}, fe.SelectorItem{ID: "a", Label: "a", Detail: detail}, 4, 60))
		if !strings.Contains(row, "  "+want) {
			t.Errorf("%q = %q", detail, row)
		}
	}
}

func TestCommandWords_MatchTheCommandsOfPiG(t *testing.T) {
	t.Parallel()

	source, err := os.ReadFile("../../../.pig/source/internal/codingagent/slash_commands.go")
	if err != nil {
		t.Skip("PiG's source is not here")
	}

	text := strings.ReplaceAll(string(source), `"Quit " + AppName`, `"Quit pig"`)
	for words := range commandWords {
		if !strings.Contains(text, `"`+words+`"`) {
			t.Errorf("PiG has no command described as %q", words)
		}
	}
}

func TestCompletion_StaysNarrowOnAWideTerminal(t *testing.T) {
	s, _ := testSession(t)
	s.columns = 210
	withEditor(s, "/")
	withCompletion(s, "/", 0, commandItems(3)...)

	for _, row := range popupRows(s) {
		if width := ansi.StringWidth(row); width > maxCompletion+2 { // the margin
			t.Errorf("the row is %d cells wide: %q", width, row)
		}
	}
}

func TestCompletion_StaysInTheRowsAboveTheEditor(t *testing.T) {
	s, _ := testSession(t)
	withCompletion(s, "/", 0, commandItems(5)...)

	const top = 4 // one row of the list between its borders

	grid := make([][]segment, s.rows)
	s.putCompletion(grid, layout.Geometry{
		Chat: layout.Rect{Y: 1, W: 40, H: top - 1}, Editor: layout.Rect{Y: top, W: 40, H: 5},
	})

	if grid[top-1] == nil || grid[top] != nil {
		t.Errorf("the list leaves the chat: %d segments on the editor's first row", len(grid[top]))
	}
}
