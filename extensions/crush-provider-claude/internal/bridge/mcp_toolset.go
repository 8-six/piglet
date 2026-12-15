package bridge

import (
	"context"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/mcptools"
)

// Goroutines of one query (port of index.ts consumeQuery and the lifecycle around it):
//   - the consume goroutine (runConsume) is the only reader of client.Frames() and
//     the only caller of the stream processors; it also tears the query down;
//   - the writer goroutine (pumpPrompt) is the only caller of client.WriteUser and
//     EndInput, fed by the PromptStream;
//   - MCP handler goroutines (toolCallHandler) are started by the client and park
//     on a per-call channel until deliverToolResults or releasePendingToolCalls
//     answers them.
// Locks: q.mu guards QueryContext state and is never held across Push, Notify, WriteUser, a channel operation or a call
// that takes Bridge.mu.

// mcpToolSet is the pi tools split by how Claude Code reaches them, with the name maps in both directions.
type mcpToolSet struct {
	// served are the pi tools served over MCP.
	served []map[string]any
	// builtin are the Claude Code tools standing for web tools pi lists; never nil.
	builtin []string
	// toSdk maps a pi tool name to the SDK's, toPi the reverse.
	toSdk, toPi map[string]string
}

// resolveMcpTools lists the pi tools to serve over MCP, minus excludeToolName, with the name maps in both directions
// (each under the exact and the lower-cased SDK name, as Claude sometimes lowercases it). A pi tool named in webTools
// is not served: it stands for the Claude Code tool webTools maps it to, which is listed in builtinTools (never nil).
func resolveMcpTools(piContext map[string]any, webTools map[string]string) mcpToolSet {
	set := mcpToolSet{builtin: []string{}, toSdk: map[string]string{}, toPi: map[string]string{}}

	for _, raw := range list(piContext["tools"]) {
		tool := obj(raw)

		name := str(tool[keyName])
		if tool == nil {
			continue
		}

		if cc, ok := webTools[name]; ok {
			set.builtin = append(set.builtin, cc)
			set.toSdk[name] = cc
			set.toSdk[strings.ToLower(name)] = cc
			set.toPi[cc] = name
			set.toPi[strings.ToLower(cc)] = name

			continue
		}

		sdkName := convert.MCPToolPrefix + name

		set.served = append(set.served, tool)
		set.toSdk[name] = sdkName
		set.toSdk[strings.ToLower(name)] = sdkName
		set.toPi[sdkName] = name
		set.toPi[strings.ToLower(sdkName)] = name
	}

	return set
}

// buildMcpServer is the MCP server bridging pi's tools to Claude Code; its tool handlers park on q. nil when there are
// no tools.
func (b *Bridge) buildMcpServer(tools []map[string]any, q *QueryContext) (*mcptools.Server, error) {
	if len(tools) == 0 {
		//nolint:nilnil // nil means there is nothing to return, and the callers check for it
		return nil, nil
	}

	defs := make([]mcptools.ToolDef, len(tools))
	for i, tool := range tools {
		name := str(tool[keyName])
		defs[i] = mcptools.ToolDef{
			Name: name, Description: str(tool["description"]), InputSchema: obj(tool["parameters"]),
			Handler: b.toolCallHandler(q, name),
		}
	}

	return mcptools.NewServer(convert.MCPServerName, defs)
}

// toolCallHandler is the MCP handler for pi tool toolName. The handler and pi's result arrive in either order, hence
// the two maps: a result that landed first waits in pendingResults for the handler to claim, and a handler that came
// first parks in pendingToolCalls. The tool use id from the call's _meta pairs them.
func (b *Bridge) toolCallHandler(q *QueryContext, toolName string) func(
	ctx context.Context, toolUseID string, args map[string]any,
) (convert.McpResult, error) {
	return func(ctx context.Context, toolUseID string, _ map[string]any) (convert.McpResult, error) {
		q.mu.Lock()
		if result, ok := q.pendingResults[toolUseID]; ok {
			delete(q.pendingResults, toolUseID)
			remaining := len(q.pendingResults)
			q.mu.Unlock()
			b.debugf("mcp handler: %s [%s] → resolved from queue (%d remaining)", toolName, toolUseID, remaining)

			return result, nil
		}

		reply := make(chan convert.McpResult, 1)
		q.pendingToolCalls[toolUseID] = PendingToolCall{ToolName: toolName, reply: reply, Resolve: func(r convert.McpResult) {
			select {
			case reply <- r:
			default:
			}
		}}
		q.mu.Unlock()
		b.debugf("mcp handler: %s [%s] → waiting", toolName, toolUseID)

		select {
		case r := <-reply:
			return r, nil
		case <-ctx.Done():
			// Claude Code cancelled the call, so a result resolved into it now goes nowhere, as in the TypeScript. Drop
			// this call's entry, not one a later call registered.
			q.mu.Lock()
			if p, ok := q.pendingToolCalls[toolUseID]; ok && p.reply == reply {
				delete(q.pendingToolCalls, toolUseID)
			}
			q.mu.Unlock()

			return convert.McpResult{}, ctx.Err()
		}
	}
}
