package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestAdoptNative_StandsInForPiGsModelSelector(t *testing.T) {
	s, h := testSession(t)
	withModels(s)
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "sel", Node: fe.Selector{Title: nativeModelTitle}})
	s.adoptNative()

	if !s.choose.open || s.choose.native != "sel" || !s.drawsNative("sel") {
		t.Fatalf("chooser = %+v", s.choose)
	}

	s.dismissNative()

	if len(h.acts) != 1 || h.acts[0].Kind != fe.Dismiss || s.skipNative != "sel" {
		t.Errorf("acts = %+v", h.acts)
	}

	s.dock = nil
	s.adoptNative()

	if s.choose.open || s.hideNative != "" {
		t.Error("the chooser outlived the selector")
	}
}

func TestAdoptNative_SkipsWithNothingToList(t *testing.T) {
	s, _ := testSession(t)
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "sel", Node: fe.Selector{Title: nativeThinkingTitle}})
	s.adoptNative()

	if s.choose.open || s.skipNative != "sel" || nativeKind(fe.Selector{Title: "x"}) != "" {
		t.Errorf("skip = %q", s.skipNative)
	}
}
