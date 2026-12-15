package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/modelpicker"
)

func TestModelRowsGroupPinnedAndProviders(t *testing.T) {
	entries := []modelpicker.Entry{
		{Value: "b/x", Title: "X", Detail: "Provider B", Tag: modelpicker.PinnedTag},
		{Value: "a/y", Title: "Y", Detail: "Provider A"},
		{Value: "b/z", Title: "Z", Detail: "Provider B"},
	}

	rows := modelRows(entries)
	if len(rows) != 6 || rows[0].Title != "Pinned" || rows[2].Title != "Provider A" || rows[4].Title != "Provider B" {
		t.Fatalf("rows = %+v", rows)
	}

	if firstChoice(rows) != 1 || !rows[0].Header || rows[1].Header {
		t.Errorf("selection rows = %+v", rows)
	}
}

func TestModelHeadersFollowFilteringAndNavigation(t *testing.T) {
	list := modelpicker.List{Available: []modelpicker.Model{{Provider: "a", ID: "one"}, {Provider: "b", ID: "two"}}}

	rows := modelRows(list.Entries("two"))
	if len(rows) != 2 || rows[0].Title != "b" || !rows[0].Header {
		t.Fatalf("filtered rows = %+v", rows)
	}

	s := &session{}
	s.live.state.Models = &list
	s.choose.kind = modelpicker.PickModel
	s.choose.selected = 1
	s.chooserMove(dialog.CmdDown, 4)

	if s.choose.selected != 3 {
		t.Errorf("down selected %d", s.choose.selected)
	}

	s.chooserMove(dialog.CmdPageUp, 4)

	if s.choose.selected != 1 {
		t.Errorf("page up selected %d", s.choose.selected)
	}

	if s.chooserClick("0", 1) {
		t.Error("header accepted click")
	}
}

func TestChooserWrapsAcrossGroupHeader(t *testing.T) {
	s := &session{}
	s.live.state.Models = &modelpicker.List{
		Available: []modelpicker.Model{{Provider: "a", ID: "one"}, {Provider: "a", ID: "two"}},
	}
	entries := s.entries()
	s.choose.selected = firstChoice(entries)
	s.chooserMove(dialog.CmdUp, len(entries))

	if got := s.entries()[s.choose.selected].Value; got != "a/two" {
		t.Fatalf("up wraps to %q", got)
	}

	s.chooserMove(dialog.CmdDown, len(entries))

	if got := s.entries()[s.choose.selected].Value; got != "a/one" {
		t.Fatalf("down wraps to %q", got)
	}
}

func nativeSession(title string, acts *[]fe.Action) *session {
	s := &session{}
	s.env.Act = func(a fe.Action) { *acts = append(*acts, a) }
	s.live.state.Models = &modelpicker.List{
		Available: []modelpicker.Model{{Provider: "a", ID: "one"}, {Provider: "a", ID: "two"}},
		Levels:    []string{"low", "high"},
	}
	s.dock = nodes{{id: "sel", node: fe.Selector{Title: title, Items: []fe.SelectorItem{{ID: "a/one"}}}}}

	return s
}
