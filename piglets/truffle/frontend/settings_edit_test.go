package frontend

import (
	"os"
	"slices"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/settings"
)

func TestChangeAndReset_WriteTheFile(t *testing.T) {
	s, _ := testSession(t)
	specs := settings.Specs()
	spec := specs[slices.IndexFunc(specs, func(sp settings.Spec) bool { return sp.ID == "quotaModels" })]
	st := &settingsUI{}
	s.applySpec(st, spec, "false")

	path := s.live.settingsPath(os.Getenv)
	if st.status != "" || spec.IsDefault(settings.Load(path)) {
		t.Fatalf("status = %q", st.status)
	}

	s.resetRow(st, setRow{spec: &spec})

	if !spec.IsDefault(settings.Load(path)) {
		t.Error("the reset did not write")
	}

	s.applySpec(st, spec, "not a bool")

	if st.status == "" {
		t.Error("a bad value was saved")
	}
}

func TestActLocal_DismissClosesTheDialog(t *testing.T) {
	s := &session{localSettings: true}
	s.actLocal(fe.Action{Kind: fe.Filter})

	if !s.localSettings {
		t.Error("a filter closed it")
	}

	s.actLocal(fe.Action{Kind: fe.Dismiss})

	if s.localSettings {
		t.Error("it stayed open")
	}
}
