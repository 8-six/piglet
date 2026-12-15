// Package config loads the user-facing claude.json from pig-crush's folder in the agent directory, with the reference's
// claude-bridge.json as a read-only fallback. There is no project file. Missing or unparseable files count as empty so
// the extension always starts.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// Config is claude.json.
type Config struct {
	// StartupNoticeShown is the date (YYYY-MM-DD) the one-time startup notice was shown. Written by the extension, not
	// the user.
	StartupNoticeShown string `json:"startupNoticeShown,omitempty"`
	// Provider is low-level Claude Agent SDK plumbing. Most users won't need it.
	Provider *ProviderConfig `json:"provider,omitempty"`
	// Problems lists the files Load could not read or parse, worded as the TypeScript's console.error; the extension
	// may not write stderr, so the bridge debug-logs them.
	Problems []string `json:"-"`
}

// ProviderConfig is the "provider" section: how Claude Code is run.
type ProviderConfig struct {
	StrictMcpConfig            *bool   `json:"strictMcpConfig,omitempty"`
	AutoMemoryEnabled          *bool   `json:"autoMemoryEnabled,omitempty"`
	PathToClaudeCodeExecutable *string `json:"pathToClaudeCodeExecutable,omitempty"`
	// Plan is the subscription tier ("pro" | "max" | "ultra" | "team" | "enterprise"). Every plan but "pro" enables
	// Opus 4.6 at 1M context. Unset, the extension asks `claude auth status` at load.
	Plan *string `json:"plan,omitempty"`
	// FastMode starts every session with Claude Code's fast mode on; /claude fast toggles it.
	FastMode *bool `json:"fastMode,omitempty"`
	// PromptCacheTTL is Claude Code's promptCacheTtl setting for the live session: "1h" or "5m". Unset, Claude Code
	// picks the TTL itself (1h on a subscription within plan usage, per its docs).
	PromptCacheTTL *string `json:"promptCacheTtl,omitempty"`
	// LongContextExtraUsage opts into metered 1M context usage. Enables Sonnet 4.6 [1m] on every plan and Opus 4.6 [1m]
	// on Pro.
	LongContextExtraUsage *bool `json:"longContextExtraUsage,omitempty"`
	// ForceTwoHundredK lists model ids whose declared 1M context Claude Code does not actually serve; they are pinned
	// to the bare id at 200K.
	ForceTwoHundredK []string `json:"forceTwoHundredK,omitempty"`
	// WebTools gives the model Claude Code's own WebSearch and WebFetch, as the PiG tools web_search and web_fetch.
	// Claude Code runs them itself, which a subscription covers; the PiG tool returns what Claude Code answered. On
	// unless set to false.
	WebTools *bool `json:"webTools,omitempty"`
}

// WebToolNames maps each PiG web tool to the Claude Code tool that runs it.
//
//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var WebToolNames = map[string]string{
	"web_search": "WebSearch",
	"web_fetch":  "WebFetch",
}

// EnabledWebTools are the web tools provider.webTools turns on (PiG name to Claude Code name), empty when it is off.
// Only the web tools can be: any other builtin (Bash, Edit, ...) would act on the machine before PiG is told of the
// call.
func (p *ProviderConfig) EnabledWebTools() map[string]string {
	if p != nil && p.WebTools != nil && !*p.WebTools {
		return nil
	}

	return WebToolNames
}

// GlobalConfigPath is claude.json in pig-crush's folder of the agent directory, the file the extension writes and the
// settings page edits.
func GlobalConfigPath(agentDir string) string {
	return filepath.Join(agentDir, "pig-crush", "claude.json")
}

// LegacyConfigPath is the claude-bridge.json the reference extension kept in the agent directory. It is only read, and
// only while [GlobalConfigPath] does not exist.
func LegacyConfigPath(agentDir string) string {
	return filepath.Join(agentDir, "claude-bridge.json")
}

// ReadPath is the file the settings are read from: [GlobalConfigPath] when it exists, else [LegacyConfigPath] when that
// exists, else [GlobalConfigPath].
func ReadPath(agentDir string) string {
	path := GlobalConfigPath(agentDir)

	_, err := os.Stat(path)
	if err == nil {
		return path
	}

	if legacy := LegacyConfigPath(agentDir); fileExists(legacy) {
		return legacy
	}

	return path
}

func fileExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

// ClaudeCodeSettings returns the settings object handed to Claude Code; auto-memory is off unless set.
func ClaudeCodeSettings(p *ProviderConfig) map[string]any {
	enabled := false
	if p != nil && p.AutoMemoryEnabled != nil {
		enabled = *p.AutoMemoryEnabled
	}

	return map[string]any{"autoMemoryEnabled": enabled}
}

// Load reads the global file. There is no project config (pi-claude-bridge #198): a cloned repo could otherwise point
// the bridge at its own Claude Code executable or turn on metered billing. An unreadable or unparseable file counts as
// empty and is listed in Problems.
func Load(agentDir string) Config {
	cfg := Config{}
	path := ReadPath(agentDir)

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	data, err := os.ReadFile(path)
	if err == nil {
		err = decodeValidKeys(data, &cfg)
	}

	if err != nil && !os.IsNotExist(err) {
		cfg.Problems = append(cfg.Problems, fmt.Sprintf("claude-bridge: failed to parse %s: %v", path, err))
	}

	if cfg.Provider == nil {
		cfg.Provider = &ProviderConfig{}
	}

	return cfg
}

// decodeValidKeys merges the keys of a JSON file into cfg, skipping any key whose value has the wrong type (TS passes
// those through; encoding/json would leave a zero-value pointer behind). A syntax error leaves cfg untouched and is
// returned.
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
// encoding/json would also match other casings; JavaScript object keys do not.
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
// user's whole config with just this marker. Losing the notice is the cheaper failure; it simply shows again next
// session.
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
