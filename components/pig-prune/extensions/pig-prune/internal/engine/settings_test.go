package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte(body), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

//nolint:cyclop // checks every default value
func TestDefaults_MatchTheDocumentedValues(t *testing.T) {
	d := Defaults()
	if !d.Enabled || !d.Strategies.Dedupe || !d.Strategies.Superseded || !d.Strategies.Errors {
		t.Fatalf("defaults = %+v", d)
	}

	if strings.Join(d.Strategies.DedupeTools, ",") != "find,grep,ls,read" || d.Strategies.ErrorMinTurns != 4 {
		t.Fatalf("strategy defaults = %+v", d.Strategies)
	}

	if d.Protect.RecentTurns != 4 || d.Protect.MinTokens != 200 || len(d.Protect.Tools) != 0 || len(d.Protect.Paths) != 0 {
		t.Fatalf("protect defaults = %+v", d.Protect)
	}

	if d.Gate.Horizon != 10 || d.Gate.Margin != 2 || !d.Gate.WarmPrunes || !d.ContextCap.Enabled ||
		d.ContextCap.MaxTokens != 0 || d.Compress.Enabled {
		t.Fatalf("gate/cap/compress defaults = %+v", d)
	}

	if len(settingFields) != 17 {
		t.Fatalf("settings fields = %d, want 16", len(settingFields))
	}
}
