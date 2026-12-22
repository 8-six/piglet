package engine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

//nolint:cyclop // checks each key type and each validation failure
func TestSource_SetWritesAndValidates(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prune.json")
	writeTestFile(t, file, `{"gate":{"margin":3},"unknownKey":true}`)

	var src source

	src.use([]string{file})

	err := src.Set("gate.horizon", "25")
	if err != nil {
		t.Fatal(err)
	}

	err = src.Set("contextCap.maxTokens", "300000")
	if err != nil {
		t.Fatal(err)
	}

	err = src.Set("protect.tools", "read, grep")
	if err != nil {
		t.Fatal(err)
	}

	err = src.Set("compress.enabled", "true")
	if err != nil {
		t.Fatal(err)
	}

	err = src.Set("gate.margin", "2.5")
	if err != nil {
		t.Fatal(err)
	}

	cfg := src.get()
	if cfg.Gate.Horizon != 25 || cfg.ContextCap.MaxTokens != 300_000 ||
		len(cfg.Protect.Tools) != 2 || !cfg.Compress.Enabled || cfg.Gate.Margin != 2.5 {
		t.Fatalf("set settings = %+v", cfg)
	}

	data, err := os.ReadFile(file) //nolint:gosec // test reads the temporary settings file it wrote
	if err != nil {
		t.Fatal(err)
	}

	var doc map[string]any

	err = json.Unmarshal(data, &doc)
	if err != nil {
		t.Fatal(err)
	}

	unknown, _ := doc["unknownKey"].(bool)

	gate, _ := doc["gate"].(map[string]any)
	if !unknown || gate["margin"] != 2.5 {
		t.Fatalf("doc = %s", data)
	}

	err = src.Set("nope", "1")
	if !errors.Is(err, ErrUnknownSetting) {
		t.Fatalf("unknown setting err = %v", err)
	}

	for _, bad := range [][2]string{
		{"gate.horizon", "0"}, {"gate.horizon", "abc"}, {"enabled", "maybe"}, {"protect.tools", "["},
	} {
		err = src.Set(bad[0], bad[1])
		if err == nil {
			t.Errorf("set %s %s should fail", bad[0], bad[1])
		}
	}
}
