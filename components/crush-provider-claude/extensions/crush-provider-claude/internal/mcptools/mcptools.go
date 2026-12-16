// Package mcptools is the JSON-RPC side of the in-process MCP server through which Claude Code reaches pi's tools.
package mcptools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
)

// Claude Code drops an MCP tool whose input schema has a top-level anyOf/oneOf/allOf, so the server advertises a flat
// object instead, built the way Claude Code's own normalizer does: root properties win over branch ones, root
// `required` stays, allOf requirements join it, and `$ref`s into the root's `$defs`/`definitions` are followed.
var rootCombinators = []string{"anyOf", "oneOf", "allOf"} //nolint:gochecknoglobals // read-only table

var localRef = regexp.MustCompile(`^#/(\$defs|definitions)/([^/]+)$`)

func asRecord(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)

	return m, ok
}

func asSlice(v any) []any {
	switch s := v.(type) {
	case []any:
		return s
	case []string:
		out := make([]any, len(s))
		for i, e := range s {
			out[i] = e
		}

		return out
	case []map[string]any:
		out := make([]any, len(s))
		for i, e := range s {
			out[i] = e
		}

		return out
	}

	return nil
}

func resolveLocalRef(branch any, root map[string]any) any {
	b, ok := asRecord(branch)
	if !ok {
		return branch
	}

	ref, ok := b["$ref"].(string)
	if !ok {
		return branch
	}

	match := localRef.FindStringSubmatch(ref)
	if match == nil {
		return branch
	}

	defs, _ := asRecord(root[match[1]])
	if target, ok := asRecord(defs[match[2]]); ok {
		return target
	}

	return branch
}

// branchGroup names a branch by its required keys, else by all of its keys.
func branchGroup(branch any) (string, bool) {
	b, ok := asRecord(branch)
	if !ok {
		return "", false
	}

	if req := asSlice(b["required"]); len(req) > 0 {
		names := make([]string, 0, len(req))
		for _, r := range req {
			s, ok := r.(string)
			if !ok {
				names = nil

				break
			}

			names = append(names, s)
		}

		if names != nil {
			return strings.Join(names, ", "), true
		}
	}

	props, _ := asRecord(b["properties"])
	if len(props) == 0 {
		return "", false
	}

	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return strings.Join(keys, ", "), true
}

func combinatorNote(combinators []string, branchesOf func(string) []any) string {
	has := func(key string) bool {
		return slices.Contains(combinators, key)
	}
	if !has("anyOf") && !has("oneOf") {
		return "Input constraint: all listed parameters apply together (flattened from a JSON Schema allOf)."
	}

	key, rule := "anyOf", "Provide parameters for at least one of"
	if has("oneOf") {
		key, rule = "oneOf", "Provide parameters for exactly one of"
	}

	var groups []string

	seen := map[string]bool{}
	for _, branch := range branchesOf(key) {
		if g, ok := branchGroup(branch); ok && !seen[g] {
			seen[g] = true
			groups = append(groups, "("+g+")")
		}
	}

	if len(groups) == 0 {
		return fmt.Sprintf(
			"Input constraint: %s the documented parameter groups (flattened from a JSON Schema %s).", rule, key,
		)
	}

	return fmt.Sprintf("Input constraint: %s: %s.", rule, strings.Join(groups, " or "))
}

// flattenRootCombinators returns the flat schema and, when it flattened anything, the note restating the lost
// constraint.
func flattenRootCombinators(schema map[string]any) (map[string]any, string) { //nolint:cyclop,funlen,gocognit
	var combinators []string

	for _, key := range rootCombinators {
		if _, ok := schema[key]; ok {
			combinators = append(combinators, key)
		}
	}

	if len(combinators) == 0 {
		return schema, ""
	}

	branchesOf := func(key string) []any {
		branches := asSlice(schema[key])

		out := make([]any, len(branches))
		for i, b := range branches {
			out[i] = resolveLocalRef(b, schema)
		}

		return out
	}
	properties := map[string]any{}
	required := []string{}
	addProperties := func(source any) {
		src, ok := asRecord(source)
		if !ok {
			return
		}

		props, _ := asRecord(src["properties"])
		for k, v := range props {
			if _, dup := properties[k]; !dup {
				properties[k] = v
			}
		}
	}
	addRequired := func(source any) {
		src, ok := asRecord(source)
		if !ok {
			return
		}

		for _, r := range asSlice(src["required"]) {
			s, ok := r.(string)
			if !ok {
				continue
			}

			dup := false
			for _, have := range required {
				dup = dup || have == s
			}

			if !dup {
				required = append(required, s)
			}
		}
	}

	addProperties(schema)

	for _, key := range combinators {
		for _, branch := range branchesOf(key) {
			addProperties(branch)
		}
	}

	addRequired(schema)

	for _, branch := range branchesOf("allOf") {
		addRequired(branch)
	}

	flat := map[string]any{}
	maps.Copy(flat, schema)

	for _, key := range rootCombinators {
		delete(flat, key)
	}

	flat["type"] = "object"

	flat["properties"] = properties
	if len(required) > 0 {
		flat["required"] = required
	} else {
		delete(flat, "required")
	}

	return flat, combinatorNote(combinators, branchesOf)
}

// toolUseIDMeta is the _meta key Claude Code stamps on every tools/call with the id of the tool_use block it came from,
// the only reliable way to pair a call with its result.
const toolUseIDMeta = "claudecode/toolUseId"

// MCP SDK 1.29.0 types.js: SUPPORTED_PROTOCOL_VERSIONS, newest first.
//
//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var supportedProtocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05", "2024-10-07"}

const (
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

// ToolDef is one tool the server advertises.
type ToolDef struct {
	Name, Description string
	InputSchema       map[string]any
	Handler           func(ctx context.Context, toolUseID string, args map[string]any) (convert.McpResult, error)
}

// Server is immutable after NewServer, so Handle is safe for concurrent use.
type Server struct {
	name   string
	tools  []ToolDef
	byName map[string]ToolDef
}

// NewServer rejects any tool whose input schema is not an object schema.
func NewServer(name string, tools []ToolDef) (*Server, error) {
	s := &Server{name: name, tools: slices.Clone(tools), byName: map[string]ToolDef{}}
	for _, t := range tools {
		s.byName[t.Name] = t
	}

	for _, t := range tools {
		if t.InputSchema == nil {
			//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
			return nil, fmt.Errorf("%s: MCP tool parameters must be an object schema, got undefined", t.Name)
		}

		if t.InputSchema["type"] != "object" {
			//nolint:errchkjson // plain values, so encoding cannot fail
			shown, _ := json.Marshal(t.InputSchema)

			//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
			return nil, fmt.Errorf("%s: MCP tool parameters must be an object schema, got %s", t.Name, shown)
		}
	}

	return s, nil
}

type rpcError struct {
	code    int
	message string
}

func (e *rpcError) Error() string { return e.message }

// Handle answers one JSON-RPC message.
func (s *Server) Handle(ctx context.Context, msg json.RawMessage) (reply json.RawMessage, hasReply bool, err error) {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}

	err = json.Unmarshal(msg, &req)
	if err != nil {
		return nil, false, fmt.Errorf("mcptools: invalid JSON-RPC message: %w", err)
	}

	if req.Method == "" || req.ID == nil {
		return nil, false, nil // notification, or a response we never asked for
	}

	result, callErr := s.dispatch(ctx, req.Method, req.Params)
	if ctx.Err() != nil {
		//nolint:nilerr // a cancelled context ends the call quietly, as the reference does
		return nil, false, nil
	}

	out := map[string]any{"jsonrpc": "2.0", "id": req.ID}

	if callErr != nil {
		code := codeInternalError

		re := &rpcError{}
		if errors.As(callErr, &re) {
			code = re.code
		}

		out["error"] = map[string]any{"code": code, "message": callErr.Error()}
	} else {
		out["result"] = result
	}

	b, err := json.Marshal(out)
	if err != nil {
		return nil, false, err
	}

	return b, true, nil
}

func (s *Server) dispatch(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}

		_ = json.Unmarshal(params, &p) // malformed input keeps the zero value

		version := supportedProtocolVersions[0]
		for _, v := range supportedProtocolVersions {
			if v == p.ProtocolVersion {
				version = v
			}
		}

		return map[string]any{
			"protocolVersion": version, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": s.name, "version": "1.0.0"},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return s.list(), nil
	case "tools/call":
		return s.call(ctx, params)
	}

	return nil, &rpcError{codeMethodNotFound, "Method not found"}
}

func (s *Server) list() any {
	tools := make([]any, 0, len(s.tools))
	for _, t := range s.tools {
		schema, note := flattenRootCombinators(t.InputSchema)

		var parts []string

		for _, p := range []string{note, t.Description} {
			if p != "" {
				parts = append(parts, p)
			}
		}

		tools = append(
			tools, map[string]any{"name": t.Name, "description": strings.Join(parts, "\n\n"), "inputSchema": schema},
		)
	}

	return map[string]any{"tools": tools}
}

func (s *Server) call(ctx context.Context, params json.RawMessage) (any, error) {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
		Meta      map[string]any `json:"_meta"` //nolint:tagliatelle // wire format of the Claude Code CLI
	}

	err := json.Unmarshal(params, &p)
	if err != nil || p.Name == "" {
		return nil, &rpcError{codeInvalidParams, "Invalid tools/call request: params must be an object with a tool name"}
	}

	tool, ok := s.byName[p.Name]
	if !ok {
		//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
		return nil, fmt.Errorf("Unknown tool: %s", p.Name)
	}

	id, ok := p.Meta[toolUseIDMeta].(string)
	if !ok {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return nil, fmt.Errorf(
			"%s: tools/call is missing _meta[%q] — cannot pair the result with its tool call", tool.Name, toolUseIDMeta,
		)
	}

	if p.Arguments == nil {
		p.Arguments = map[string]any{}
	}

	if tool.Handler == nil {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return nil, fmt.Errorf("%s: tool has no handler", tool.Name)
	}

	res, err := tool.Handler(ctx, id, p.Arguments)
	if err != nil {
		return nil, err
	}

	content := res.Content
	if content == nil {
		content = convert.McpContent{}
	}

	return map[string]any{"content": content, "isError": res.IsError}, nil
}
