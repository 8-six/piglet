//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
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
func TestDefaults(t *testing.T) {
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

	if len(settingFields) != 16 {
		t.Fatalf("settings fields = %d, want 16", len(settingFields))
	}
}

func TestLoadMergeAndProjectOverride(t *testing.T) {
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

func TestPerFieldValidationFallsBackToDefaults(t *testing.T) {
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

func TestUnknownKeysAndBrokenFiles(t *testing.T) {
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

func TestSourceReloadAndAutoRefresh(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prune.json")

	var src source

	src.use([]string{file})

	if got := src.get(); got.Gate.Horizon != 10 {
		t.Fatalf("default source = %+v", got)
	}

	writeTestFile(t, file, `{"gate":{"horizon":15}}`)

	if got := src.get(); got.Gate.Horizon != 15 {
		t.Fatalf("refreshed = %+v", got)
	}

	writeTestFile(t, file, `{"gate":{"horizon":16}}`)

	err := src.reload()
	if err != nil {
		t.Fatal(err)
	}

	if got := src.get(); got.Gate.Horizon != 16 {
		t.Fatalf("reloaded = %+v", got)
	}

	writeTestFile(t, file, `{"bad":1}`)

	err = src.reload()
	if err == nil {
		t.Fatal("unknown key should be reported")
	}

	if keys := src.unknownKeys(); len(keys) != 1 || keys[0] != "bad" {
		t.Fatalf("unknown keys = %v", keys)
	}

	if len(src.errors()) == 0 || src.failure() == nil {
		t.Fatalf("errors = %v failure = %v", src.errors(), src.failure())
	}
}

//nolint:cyclop,funlen // checks each key type and each validation failure
func TestSetWritesAndValidates(t *testing.T) {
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

func TestSettingsPathsAndProjectLegacy(t *testing.T) {
	base := t.TempDir()
	if got := GlobalPath(base); got != filepath.Join(base, "pig-crush", "prune.json") {
		t.Fatalf("global path = %q", got)
	}

	cwd := filepath.Join(base, "work")

	want := filepath.Join(cwd, ".pi", "crush-cache-aware-prune.json")
	if got := ProjectPath(cwd); got != want {
		t.Fatalf("project path = %q", got)
	}

	old := filepath.Join(cwd, ".pi", "crush-prune.json")
	writeTestFile(t, old, `{}`)

	if got := ProjectPath(cwd); got != old {
		t.Fatalf("legacy project path = %q", got)
	}

	writeTestFile(t, want, `{}`)

	if got := ProjectPath(cwd); got != want {
		t.Fatalf("new project path should win: %q", got)
	}

	if got := settingsPaths(base, cwd); len(got) != 2 {
		t.Fatalf("paths = %v", got)
	}
}

func TestSettingsSchemaMatchesFields(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "prune.schema.json"))
	if err != nil {
		t.Fatal(err)
	}

	var schema map[string]any

	err = json.Unmarshal(data, &schema)
	if err != nil {
		t.Fatalf("schema JSON: %v", err)
	}

	got := schemaKeys(object(schema["properties"]), "")
	for key := range settingFields {
		if !got[key] {
			t.Errorf("schema missing %s", key)
		}
	}

	if len(got) != len(settingFields) {
		t.Errorf("schema keys = %v", got)
	}
}

func schemaKeys(props map[string]any, prefix string) map[string]bool {
	out := map[string]bool{}

	for key, raw := range props {
		full := key
		if prefix != "" {
			full = prefix + "." + key
		}

		if nested := object(object(raw)["properties"]); len(nested) > 0 {
			for k := range schemaKeys(nested, full) {
				out[k] = true
			}
		} else {
			out[full] = true
		}
	}

	return out
}

//nolint:cyclop,funlen // validates both files, their merged load and invalid fixtures
func TestSettingsFilesValidateAgainstSchema(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "prune.schema.json"))
	if err != nil {
		t.Fatal(err)
	}

	var schema map[string]any

	err = json.Unmarshal(data, &schema)
	if err != nil {
		t.Fatalf("schema JSON: %v", err)
	}

	global := map[string]any{
		"enabled": true,
		"strategies": map[string]any{
			"dedupe": true, "dedupeTools": []any{"find", "grep"}, "superseded": false,
			"errors": true, "errorMinTurns": 3,
		},
		"protect": map[string]any{
			"recentTurns": 2, "tools": []any{"mytool"}, "paths": []any{"secrets/**"}, "minTokens": 100,
		},
		"gate":       map[string]any{"horizon": 20, "margin": 2.5, "warmPrunes": false},
		"contextCap": map[string]any{"enabled": true, "maxTokens": 128_000},
		"compress":   map[string]any{"enabled": true},
	}
	project := map[string]any{
		"strategies": map[string]any{"dedupeTools": []any{"read"}},
		"gate":       map[string]any{"margin": 1},
		"contextCap": map[string]any{"maxTokens": 0},
	}

	for name, doc := range map[string]map[string]any{"global": global, "project": project} {
		if errs := validateAgainstSchema(schema, doc, "$"); len(errs) > 0 {
			t.Errorf("%s settings violate schema: %v", name, errs)
		}
	}

	base := t.TempDir()
	agent, cwd := filepath.Join(base, "agent"), filepath.Join(base, "work")
	globalPath, projectPath := GlobalPath(agent), ProjectPath(cwd)

	for path, doc := range map[string]map[string]any{globalPath: global, projectPath: project} {
		body, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}

		writeTestFile(t, path, string(body))
	}

	cfg, err := load(settingsPaths(agent, cwd)...)
	if err != nil {
		t.Fatalf("load valid files: %v", err)
	}

	if !cfg.Enabled || cfg.Gate.Horizon != 20 || cfg.Gate.Margin != 1 || cfg.ContextCap.MaxTokens != 0 ||
		!cfg.Compress.Enabled || strings.Join(cfg.Strategies.DedupeTools, ",") != "read" {
		t.Fatalf("merged settings = %+v", cfg)
	}

	invalid := map[string]map[string]any{
		"unknown top key":    {"mystery": true},
		"unknown nested key": {"gate": map[string]any{"other": 1}},
		"wrong bool type":    {"enabled": "yes"},
		"wrong list item":    {"protect": map[string]any{"tools": []any{1}}},
		"below minimum":      {"contextCap": map[string]any{"maxTokens": -1}},
		"above maximum":      {"gate": map[string]any{"margin": 21}},
		"fractional int":     {"gate": map[string]any{"horizon": 1.5}},
	}

	for name, doc := range invalid {
		if errs := validateAgainstSchema(schema, doc, "$"); len(errs) == 0 {
			t.Errorf("%s should violate schema", name)
		}
	}
}

// and bounds
//
//nolint:cyclop,gocognit,funlen // small JSON Schema subset: type, properties, additionalProperties, items, required
func validateAgainstSchema(schema map[string]any, value any, path string) []string {
	typ, _ := schema["type"].(string)

	switch typ {
	case "object":
		obj, ok := value.(map[string]any)
		if !ok {
			return []string{path + ": expected object"}
		}

		var errs []string

		props := object(schema["properties"])
		for key, item := range obj {
			sub, known := props[key]
			if !known {
				if allow, ok := schema["additionalProperties"].(bool); ok && !allow {
					errs = append(errs, fmt.Sprintf("%s: unknown property %q", path, key))
				}

				continue
			}

			errs = append(errs, validateAgainstSchema(object(sub), item, path+"."+key)...)
		}

		required := list(schema["required"])
		for _, raw := range required {
			key, _ := raw.(string)
			if _, present := obj[key]; !present {
				errs = append(errs, fmt.Sprintf("%s: missing required %q", path, key))
			}
		}

		return errs
	case "array":
		items, ok := value.([]any)
		if !ok {
			return []string{path + ": expected array"}
		}

		var errs []string

		if itemSchema := object(schema["items"]); len(itemSchema) > 0 {
			for i, item := range items {
				errs = append(errs, validateAgainstSchema(itemSchema, item, fmt.Sprintf("%s[%d]", path, i))...)
			}
		}

		return errs
	case "boolean":
		if _, ok := value.(bool); !ok {
			return []string{path + ": expected boolean"}
		}

		return nil
	case "string":
		if _, ok := value.(string); !ok {
			return []string{path + ": expected string"}
		}

		return nil
	case "integer", "number":
		n, ok := schemaNumber(value)
		if !ok || typ == "integer" && math.Trunc(n) != n {
			return []string{path + ": expected " + typ}
		}

		var errs []string

		if minVal, ok := schemaNumber(schema["minimum"]); ok && n < minVal {
			errs = append(errs, fmt.Sprintf("%s: %v below minimum %v", path, n, minVal))
		}

		if maxVal, ok := schemaNumber(schema["maximum"]); ok && n > maxVal {
			errs = append(errs, fmt.Sprintf("%s: %v above maximum %v", path, n, maxVal))
		}

		return errs
	default:
		return nil
	}
}

func schemaNumber(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	default:
		return 0, false
	}
}
