package ccproto

import (
	"context"
	"encoding/json"
	"fmt"
)

func (p *Process) sendSuccess(id string, payload any) {
	_ = p.writeJSON(map[string]any{fieldType: typeControlResponse, fieldResponse: map[string]any{
		fieldSubtype: "success", fieldRequestID: id, fieldResponse: payload,
	}})
}

func (p *Process) sendError(id, text string) {
	_ = p.writeJSON(map[string]any{fieldType: typeControlResponse, fieldResponse: map[string]any{
		fieldSubtype: fieldError, fieldRequestID: id, fieldError: text,
	}})
}

// serveRequest starts a goroutine for one inbound control request; duplicate in-flight ids are ignored.
func (p *Process) serveRequest(h frameHead) {
	p.mu.Lock()
	if _, dup := p.inflight[h.RequestID]; dup {
		p.mu.Unlock()

		return
	}

	if p.stopping {
		p.mu.Unlock()

		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	p.inflight[h.RequestID] = cancel
	p.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			p.mu.Lock()
			delete(p.inflight, h.RequestID)
			p.mu.Unlock()
		}()
		// A panicking handler must not kill the host process; Claude Code is answered instead of left waiting.
		defer func() {
			if r := recover(); r != nil {
				p.sendError(h.RequestID, fmt.Sprintf("claude-bridge: panic serving control request: %v", r))
			}
		}()

		p.handleRequest(ctx, h)
	}()
}

// cancelAll cancels every in-flight control request and refuses new ones. It is the end of the process's lifetime.
func (p *Process) cancelAll() {
	p.mu.Lock()
	p.stopping = true

	for _, cancel := range p.inflight {
		cancel()
	}
	p.mu.Unlock()
}

func (p *Process) cancelInflight(id string) {
	p.mu.Lock()
	cancel := p.inflight[id]
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (p *Process) handleRequest(ctx context.Context, h frameHead) {
	var req struct {
		Subtype    string          `json:"subtype"`
		ServerName string          `json:"server_name"` //nolint:tagliatelle // wire format of the Claude Code CLI
		Message    json.RawMessage `json:"message"`
		CallbackID string          `json:"callback_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
	}

	err := json.Unmarshal(h.Request, &req)
	if err != nil {
		p.sendError(h.RequestID, "Invalid control request: "+err.Error())

		return
	}

	switch req.Subtype {
	case "mcp_message":
		p.handleMcp(ctx, h.RequestID, req.ServerName, req.Message)
	case "elicitation":
		p.sendSuccess(h.RequestID, map[string]string{"action": "decline"})
	case "can_use_tool":
		p.sendError(h.RequestID, "canUseTool callback is not provided.")
	case "hook_callback":
		p.sendError(h.RequestID, "No hook callback found for ID: "+req.CallbackID)
	case "request_user_dialog", "remote_tool_call", "remote_plumbing_call", "remote_tools_probe",
		"remote_tools_reannounce":
		// left unanswered, as the SDK leaves them (reference 2 and 2.7)
	default:
		p.sendError(h.RequestID, "Unsupported control request subtype: "+req.Subtype)
	}
}

func (p *Process) handleMcp(ctx context.Context, id, server string, message json.RawMessage) {
	if p.handlers.OnMcpMessage == nil {
		p.sendError(id, "SDK MCP server not found: "+server)

		return
	}

	reply, hasReply, err := p.handlers.OnMcpMessage(ctx, server, message)
	switch {
	case err != nil:
		p.sendError(id, err.Error())
	case hasReply:
		p.sendSuccess(id, map[string]json.RawMessage{"mcp_response": reply})
	default:
		p.sendSuccess(id, map[string]json.RawMessage{"mcp_response": json.RawMessage(`{"jsonrpc":"2.0","result":{},"id":0}`)})
	}
}
