package engine

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoad_MergesAndTheProjectOverrides(t *testing.T) {
	base := t.TempDir()
	global, project := filepath.Join(base, "prune.json"), filepath.Join(base, "project.json")

	writeTestFile(t, global, `{"enabled":false,"strategies":{"dedupe":false},"gate":{"horizon":20},`+
		`"contextCap":{"maxTokens":275000},"protect":{"tools":["read"]}}`)
	writeTestFile(t, project, `{"enabled":true,"gate":{"horizon":6,"margin":3.5},"strategies":{"dedupeTools":["read"]}}`)

	cfg, err := load(global, project)
	if err != nil {
		t.Fatal(err)
	}

	if !cfg.Enabled || cfg.Strategies.Dedupe || cfg.Gate.Horizon != 6 || cfg.Gate.Margin != 3.5 {
		t.Fatalf("merged = %+v", cfg)
	}

	if len(cfg.Strategies.DedupeTools) != 1 || cfg.Strategies.DedupeTools[0] != "read" || cfg.Protect.Tools[0] != "read" {
		t.Fatalf("lists = %+v", cfg.Strategies.DedupeTools)
	}

	if cfg.ContextCap.MaxTokens != 275_000 {
		t.Fatalf("explicit cap = %+v", cfg.ContextCap)
	}
}

func TestLoad_UnknownKeysAndBrokenFiles(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prune.json")
	writeTestFile(t, file, `{"enabled":true,"mystery":{"x":1},"gate":{"horizon":4,"other":true}}`)

	cfg, diags := loadDetailed(file)
	if cfg.Gate.Horizon != 4 || !cfg.Enabled {
		t.Fatalf("valid fields = %+v", cfg)
	}

	if len(diags.unknown) != 2 || !strings.Contains(strings.Join(diags.texts, ";"), "unknown key") {
		t.Fatalf("diagnostics = %+v", diags)
	}

	writeTestFile(t, file, `{broken`)

	cfg, err := load(file)
	if err == nil || !strings.Contains(err.Error(), "decode") || !reflect.DeepEqual(cfg, Defaults()) {
		t.Fatalf("broken file = %+v, %v", cfg, err)
	}

	writeTestFile(t, file, `[]`)

	_, err = load(file)
	if err == nil || !strings.Contains(err.Error(), "top level") {
		t.Fatalf("non-object = %v", err)
	}
}

// load reads the files at paths, with their errors joined.
func load(paths ...string) (Settings, error) {
	s, d := loadDetailed(paths...)

	return s, d.err()
}
