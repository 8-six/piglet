package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingFields_MatchTheSchema(t *testing.T) {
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

//nolint:cyclop // validates both files, their merged load and invalid fixtures
func TestSettingFields_FilesValidateAgainstTheSchema(t *testing.T) {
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
//nolint:cyclop,gocognit // small JSON Schema subset: type, properties, additionalProperties, items, required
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
