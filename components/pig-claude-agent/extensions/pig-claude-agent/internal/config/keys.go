package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// decodeValidKeys merges the keys of a JSON file into cfg, skipping any key whose value has the wrong type (TS passes
// those through; encoding/json would leave a zero-value pointer behind).
func decodeValidKeys(data []byte, cfg *Config) error {
	var raw map[string]json.RawMessage

	err := json.Unmarshal(data, &raw)
	if err != nil {
		return err
	}

	for _, section := range []struct {
		key string
		dst any
	}{{"provider", &cfg.Provider}} {
		if v, ok := raw[section.key]; ok {
			delete(raw, section.key)

			var keys map[string]json.RawMessage
			if json.Unmarshal(v, &keys) == nil {
				decodeKeys(keys, section.dst)
			}
		}
	}

	decodeKeys(raw, cfg)

	return nil
}

// decodeKeys unmarshals each key into dst only if it names a field exactly and decodes cleanly into a fresh value.
func decodeKeys(keys map[string]json.RawMessage, dst any) {
	t := reflect.TypeOf(dst).Elem()
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	for k, v := range keys {
		if !slices.ContainsFunc(reflect.VisibleFields(t), func(f reflect.StructField) bool {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")

			return name == k && name != "-"
		}) {
			continue
		}

		//nolint:errchkjson // plain values, so encoding cannot fail
		obj, _ := json.Marshal(map[string]json.RawMessage{k: v})
		if json.Unmarshal(obj, reflect.New(reflect.TypeOf(dst).Elem()).Interface()) == nil {
			_ = json.Unmarshal(obj, dst) // malformed input keeps the zero value
		}
	}
}

// MarkStartupNoticeShown records date in the global config, preserving every other key.
func MarkStartupNoticeShown(agentDir, date string) error {
	return setGlobalKey(agentDir, "startupNoticeShown", date)
}

// setGlobalKey leaves an unparseable file alone and returns nil: Load reports it as empty, so rewriting would replace a
// user's whole config with just this marker.
func setGlobalKey(agentDir, key, value string) error {
	path := GlobalConfigPath(agentDir)
	keys, values := []string{}, map[string]json.RawMessage{}

	data, err := os.ReadFile(ReadPath(agentDir))
	if err == nil {
		var ok bool
		if keys, values, ok = parseObject(data); !ok {
			return nil
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	//nolint:errchkjson // plain values, so encoding cannot fail
	raw, _ := json.Marshal(value)

	if _, exists := values[key]; !exists {
		keys = append(keys, key)
	}

	values[key] = raw

	var buf bytes.Buffer

	_, _ = buf.WriteString("{")

	for i, k := range keys {
		if i > 0 {
			_, _ = buf.WriteString(",")
		}

		//nolint:errchkjson // plain values, so encoding cannot fail
		kb, _ := json.Marshal(k)

		_, _ = buf.WriteString("\n  ")
		_, _ = buf.Write(kb)
		_, _ = buf.WriteString(": ")
		_, _ = buf.Write(values[k])
	}

	_, _ = buf.WriteString("\n}")

	var out bytes.Buffer

	err = json.Indent(&out, buf.Bytes(), "", "  ")
	if err != nil {
		return err
	}

	_, _ = out.WriteString("\n")

	//nolint:gosec // G301: Claude Code reads these directories as the user, so the CLI's own mode stays
	err = os.MkdirAll(filepath.Dir(path), 0o755)
	if err != nil {
		return err
	}

	//nolint:gosec // G306: the CLI's own file mode stays, so Claude Code can read it
	return os.WriteFile(path, out.Bytes(), 0o644)
}

// parseObject returns a JSON object's keys in file order, as JavaScript preserves them.
func parseObject(data []byte) (keys []string, values map[string]json.RawMessage, ok bool) {
	if json.Unmarshal(data, &values) != nil || values == nil {
		return nil, nil, false
	}

	dec := json.NewDecoder(bytes.NewReader(data))

	_, _ = dec.Token() // opening brace
	for dec.More() {
		k, _ := dec.Token()

		var skip json.RawMessage

		_ = dec.Decode(&skip) // malformed input keeps the zero value

		if name, _ := k.(string); !slices.Contains(keys, name) {
			keys = append(keys, name)
		}
	}

	return keys, values, true
}
