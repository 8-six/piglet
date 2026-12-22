package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

// screen composes the frame and returns the cell of text.
func screen(tb testing.TB, s *session, text string) mousePoint {
	tb.Helper()
	s.compose()

	for _, p := range s.mouse.panes {
		for i, raw := range p.raw {
			before, _, found := strings.Cut(ansi.Strip(raw), text)
			if found {
				return mousePoint{Row: p.area.Y + i, Col: p.area.X + ansi.StringWidth(before)}
			}
		}
	}

	tb.Fatalf("%q is not on the screen", text)

	return mousePoint{}
}

func TestMouseEvent_DragSelectsAndCopies(t *testing.T) {
	s, h := testSession(t)
	s.chat.Apply(fe.Op{Kind: fe.Insert, ID: "a", Node: fe.MarkdownText{Role: fe.RoleUser, Text: "hello world"}})
	at := screen(t, s, "hello")
	end := mousePoint{Row: at.Row, Col: at.Col + 4}

	s.press(at)

	if !s.drag(end) || !s.release() || h.out.Len() == 0 {
		t.Errorf("selection = %+v", s.mouse.sel)
	}

	if !s.mouse.clearSelection() || s.mouse.clearSelection() {
		t.Error("the selection did not clear once")
	}
}

func TestMouseEvent_OtherButtonsDoNothing(t *testing.T) {
	s, _ := testSession(t)

	for _, event := range []mouseEvent{
		{Kind: mousePress, Button: mouseRight},
		{Kind: mouseKind(99), Button: mouseLeft},
		{Kind: mouseDrag, Button: mouseLeft},
		{Kind: mouseRelease, Button: mouseLeft},
	} {
		if s.mouseEvent(event) {
			t.Errorf("%+v changed something", event)
		}
	}

	if s.opener("x:y") != nil || s.opener(hotID(kindContext, contextTarget)) == nil {
		t.Error("openers are wrong")
	}
}
