package engine

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad_InvalidFieldFallsBackToDefault(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prune.json")
	writeTestFile(t, file, `{"enabled":"yes","gate":{"horizon":999,"margin":4},"contextCap":{"maxTokens":-1},`+
		`"protect":{"tools":[1]},"strategies":{"errorMinTurns":2}}`)

	cfg, err := load(file)
	if err == nil {
		t.Fatal("expected validation errors")
	}

	if !cfg.Enabled || cfg.Gate.Horizon != 10 || cfg.ContextCap.MaxTokens != 0 {
		t.Fatalf("fallbacks = %+v", cfg)
	}

	if cfg.Gate.Margin != 4 || cfg.Strategies.ErrorMinTurns != 2 || len(cfg.Protect.Tools) != 0 {
		t.Fatalf("valid fields = %+v", cfg)
	}

	for _, want := range []string{"enabled", "gate.horizon", "contextCap.maxTokens", "protect.tools"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}
