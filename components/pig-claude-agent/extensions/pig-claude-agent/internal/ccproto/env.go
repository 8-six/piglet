package ccproto

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// BuildEnv returns the child environment: base plus o.Env, minus NODE_OPTIONS, DEBUG, TRACEPARENT and TRACESTATE (and
// parentSessionVars when CLAUDECODE is set), with the SDK identity variables added when unset, then CCChildEnv,
// CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 (the TypeScript sets it for the child only since e93d51d; before, on
// process.env at load) and PI_CODING_AGENT=true.
func BuildEnv(base []string, o Options) []string { //nolint:cyclop,funlen,gocognit // port of the reference
	strip := map[string]bool{"NODE_OPTIONS": true, "DEBUG": true, "TRACEPARENT": true, "TRACESTATE": true}

	if slices.ContainsFunc(base, func(kv string) bool {
		k, v, _ := strings.Cut(kv, "=")

		return k == "CLAUDECODE" && v != ""
	}) {
		for _, k := range parentSessionVars {
			strip[k] = true
		}
	}

	overrides := make([]string, 0, len(o.Env))
	for _, kv := range o.Env {
		if k, v, _ := strings.Cut(kv, "="); v == "" {
			strip[k] = true
		} else {
			overrides = append(overrides, kv)
		}
	}

	inherited := slices.Concat(base, overrides)

	env := make([]string, 0, len(inherited)+extraEnvVars)
	for _, kv := range inherited {
		if !strip[strings.SplitN(kv, "=", keyValueParts)[0]] {
			env = append(env, kv)
		}
	}
	// As the SDK: the entry point and version are set when their exact-case key is missing or empty (`if (!env.X)`),
	// the session-state flag when no key matches it case-insensitively.
	value := func(key string) (v string) {
		for _, kv := range env {
			if k, val, _ := strings.Cut(kv, "="); k == key {
				v = val // the last duplicate wins
			}
		}

		return v
	}
	if value("CLAUDE_CODE_ENTRYPOINT") == "" {
		env = append(env, "CLAUDE_CODE_ENTRYPOINT=sdk-ts")
	}

	if value("CLAUDE_AGENT_SDK_VERSION") == "" {
		env = append(env, "CLAUDE_AGENT_SDK_VERSION="+sdkVersion)
	}

	if !slices.ContainsFunc(env, func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")

		return strings.EqualFold(k, "CLAUDE_CODE_SDK_READS_SESSION_STATE")
	}) {
		env = append(env, "CLAUDE_CODE_SDK_READS_SESSION_STATE=1")
	}

	keys := make([]string, 0, len(CCChildEnv))
	for k := range CCChildEnv {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	for _, k := range keys {
		env = append(env, k+"="+CCChildEnv[k])
	}

	return append(env, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "PI_CODING_AGENT=true")
}

// BuildInitialize returns the initialize control request as one JSON object without newline, with the key order the
// Node SDK writes. sdkMcpServers is omitted when there are none; no hooks are sent.
func BuildInitialize(o Options, requestID string) []byte {
	type request struct {
		Subtype            string   `json:"subtype"`
		SystemPrompt       []string `json:"systemPrompt,omitempty"`
		SDKMcpServers      []string `json:"sdkMcpServers,omitempty"`
		AppendSystemPrompt string   `json:"appendSystemPrompt,omitempty"`
		// Skills holds o.Skills only when non-nil, so an empty list is still sent.
		Skills any `json:"skills,omitempty"`
	}

	r := request{Subtype: "initialize", SDKMcpServers: o.SDKMcpServers, AppendSystemPrompt: o.AppendSystemPrompt}
	if o.SystemPromptSet {
		r.SystemPrompt = []string{o.SystemPrompt}
	}

	if o.Skills != nil {
		r.Skills = o.Skills
	}

	frame := struct {
		RequestID string  `json:"request_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
		Type      string  `json:"type"`
		Request   request `json:"request"`
	}{requestID, typeControlRequest, r}

	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	//nolint:errchkjson // plain values, so encoding cannot fail
	_ = enc.Encode(frame) // plain strings and slices cannot fail to encode

	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

const (
	// extraEnvVars is the room the spawn environment reserves for the variables the bridge sets.
	extraEnvVars = 8
	// keyValueParts splits "KEY=value" into its two parts.
	keyValueParts = 2
)
