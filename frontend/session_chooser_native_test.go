package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/modelpicker"
)

func TestPigModelSelectorBecomesOurOverlay(t *testing.T) {
	var acts []fe.Action

	s := nativeSession(nativeModelTitle, &acts)
	s.adoptNative()

	if !s.choose.open || s.choose.kind != modelpicker.PickModel || !s.drawsNative("sel") {
		t.Fatalf("choose = %+v", s.choose)
	}

	s.chooserInput("\x1b")

	if s.choose.open || len(acts) != 1 || acts[0].Kind != fe.Dismiss || acts[0].Node != "sel" {
		t.Errorf("closing: choose %+v acts %+v", s.choose, acts)
	}

	s.adoptNative()

	if s.choose.open {
		t.Error("reopened before PiG's selector went")
	}
}

func TestPigThinkingSelectorChoosesThroughPig(t *testing.T) {
	var acts []fe.Action

	s := nativeSession(nativeThinkingTitle, &acts)
	s.adoptNative()

	if s.choose.kind != modelpicker.PickThinking {
		t.Fatalf("kind = %q", s.choose.kind)
	}

	s.chooserInput("\r")

	if len(acts) != 1 || acts[0].Kind != fe.Choose || acts[0].Item != "low" {
		t.Errorf("acts = %+v", acts)
	}

	s.dock = nil
	s.adoptNative()
	s.dock = nodes{{id: "sel", node: fe.Selector{Title: nativeThinkingTitle}}}
	s.adoptNative()

	if !s.choose.open {
		t.Error("a later selector was not taken over")
	}
}

func TestOtherSelectorsStayPigs(t *testing.T) {
	var acts []fe.Action

	s := nativeSession("Resume session", &acts)
	s.adoptNative()

	if s.choose.open || s.drawsNative("sel") {
		t.Error("took over an unrelated selector")
	}
}
