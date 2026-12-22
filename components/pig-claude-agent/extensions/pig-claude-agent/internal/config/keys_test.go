package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoad_SkipsKeysOfTheWrongType(t *testing.T) {
	dir := t.TempDir()
	write(t, GlobalConfigPath(dir), `{"startupNoticeShown": 3, "provider": {"plan": "max", "fastMode": "yes",
		"Plan": "pro", "forceTwoHundredK": ["a"]}}`)

	cfg := Load(dir)
	p := cfg.Provider

	if len(cfg.Problems) != 0 || cfg.StartupNoticeShown != "" || p.FastMode != nil {
		t.Errorf("bad keys kept: %+v", cfg)
	}

	if p.Plan == nil || *p.Plan != "max" || len(p.ForceTwoHundredK) != 1 {
		t.Errorf("good keys lost: %+v", p)
	}
}

func TestMarkStartupNoticeShown_KeepsKeyOrderAndUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	write(t, LegacyConfigPath(dir), `{"zeta": 1, "provider": {"plan": "max"}}`)

	err := MarkStartupNoticeShown(dir, "2026-01-02")
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(GlobalConfigPath(dir))
	if err != nil {
		t.Fatal(err)
	}

	s := string(data)
	zeta, provider := strings.Index(s, `"zeta"`), strings.Index(s, `"provider"`)

	if zeta < 0 || provider < zeta || strings.Index(s, `"startupNoticeShown"`) < provider {
		t.Errorf("written file:\n%s", s)
	}

	if got := Load(dir).StartupNoticeShown; got != "2026-01-02" {
		t.Errorf("date = %q", got)
	}
}

func TestMarkStartupNoticeShown_LeavesABrokenFileAlone(t *testing.T) {
	dir := t.TempDir()
	write(t, GlobalConfigPath(dir), "{broken")

	err := MarkStartupNoticeShown(dir, "2026-01-02")
	if err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(GlobalConfigPath(dir))
	if string(data) != "{broken" {
		t.Errorf("file was rewritten: %q", data)
	}
}
