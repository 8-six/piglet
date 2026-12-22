package bridge

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
)

type tuiHost struct{ fakeHost }

func (*tuiHost) Mode() string { return "tui" }

func TestBridge_StartupNoticeShowsOnceInTheTUI(t *testing.T) {
	dir := t.TempDir()
	b := New(Deps{AgentDir: dir})

	plain := &fakeHost{}
	b.showStartupNoticeOnce(plain)

	host := &tuiHost{}
	b.showStartupNoticeOnce(host)
	b.showStartupNoticeOnce(host)

	if len(plain.notices) != 0 || len(host.notices) != 1 {
		t.Errorf("notices = %v, %v", plain.notices, host.notices)
	}

	if config.Load(dir).StartupNoticeShown == "" {
		t.Error("the notice was not recorded")
	}
}

func TestLongContextSettings_DefaultsToPro(t *testing.T) {
	plan, on := "max", true

	if got := LongContextSettings(nil); got.Plan != "pro" {
		t.Errorf("default = %+v", got)
	}

	got := LongContextSettings(&config.ProviderConfig{Plan: &plan, LongContextExtraUsage: &on})
	if got.Plan != "max" || !got.LongContextExtraUsage {
		t.Errorf("settings = %+v", got)
	}
}
