package bridge

import (
	"context"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/mcptools"
)

// mcpToolSet is the pi tools served over MCP, with the name maps in both directions.
type mcpToolSet struct {
	served []map[string]any
	// toSdk maps a pi tool name to the SDK's, toPi the reverse.
	toSdk, toPi map[string]string
}

// resolveMcpTools lists the pi tools to serve over MCP, with the name maps in both directions (each under the exact
// and the lower-cased SDK name, as Claude sometimes lowercases it).
func resolveMcpTools(piContext map[string]any) mcpToolSet {
	set := mcpToolSet{toSdk: map[string]string{}, toPi: map[string]string{}}

	for _, raw := range list(piContext["tools"]) {
		tool := obj(raw)

		name := str(tool[keyName])
		if tool == nil {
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

// buildMcpServer is the MCP server bridging pi's tools to Claude Code; its tool handlers park on q.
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

// toolCallHandler is the MCP handler for pi tool toolName.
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
			// Claude Code cancelled the call, so a result resolved into it now goes nowhere, as in the TypeScript.
			q.mu.Lock()
			if p, ok := q.pendingToolCalls[toolUseID]; ok && p.reply == reply {
				delete(q.pendingToolCalls, toolUseID)
			}
			q.mu.Unlock()

			return convert.McpResult{}, ctx.Err()
		}
	}
}
