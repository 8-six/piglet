package bridge

import (
	"context"
	"fmt"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/modelpolicy"
)

// extractIsolatedSummaryPrompt is the lone user message's text, for calls that are not marked one-off and so must match
// the [system, user] compaction shape exactly.
func extractIsolatedSummaryPrompt(messages []map[string]any) (string, error) {
	if len(messages) != 1 || str(messages[0]["role"]) != kindUser {
		roles := make([]string, len(messages))
		for i, m := range messages {
			roles[i] = str(m["role"])
		}

		return "", fmt.Errorf("%w, got %d (%s)", errSummaryMessages, len(messages), strings.Join(roles, ","))
	}

	prompt := extractUserPrompt(messages)
	if prompt == "" {
		return "", errSummaryPrompt
	}

	return prompt, nil
}

// isolatedFailure is the terminal error event of an isolated query.
func isolatedFailure(model map[string]any, message string) map[string]any {
	return map[string]any{
		keyType: kindError, keyReason: kindError, kindError: newAssistantOutput(model, "", kindError, message),
	}
}

func (b *Bridge) historyRewrittenBy(host Host, event string) {
	id := b.hostSessionID(host, event)
	b.markRebuildForSession(id, event)
	b.forgetSummarySession(id)
}

// closeSessionQueries closes every query the shutting-down pi session still holds.
func (b *Bridge) closeSessionQueries(piSessionID string) {
	for _, q := range b.liveContexts() {
		if q.piSessionID != piSessionID {
			continue
		}

		q.mu.Lock()
		active, pending, ps := q.activeQuery != nil, len(q.pendingToolCalls), q.promptStream != nil
		q.mu.Unlock()

		if active {
			b.debugf("session_shutdown: closing parked query — pendingToolCalls=%d promptStream=%t", pending, ps)
		} else {
			b.debugf("WARNING: session_shutdown left a context with no query — pendingToolCalls=%d promptStream=%t", pending, ps)
		}

		b.discardRewrittenQuery(context.Background(), q, "Session shut down; this query was closed.")
	}
}

// isolatedPrompt picks the summarization prompt out of the call's messages.
func isolatedPrompt(messages []map[string]any, options map[string]any) (string, error) {
	// Any one-off summarizer call (cacheRetention "none") may appear in a future pi release, so route on the marker;
	// other calls must match the compaction shape.
	if str(options["cacheRetention"]) != valueNone {
		return extractIsolatedSummaryPrompt(messages)
	}

	prompt := extractUserPrompt(messages)
	if prompt == "" {
		return "", errOneOffPrompt
	}

	return prompt, nil
}

// killLiveQueries aborts every live query, then kills every Claude Code child still running (the SDK's killAll): one
// parked at a tool call does not exit when its stdin ends and keeps calling the API.
func (b *Bridge) killLiveQueries() {
	for _, q := range b.liveContexts() {
		q.mu.Lock()
		abort := q.abort
		q.mu.Unlock()

		if abort != nil {
			abort()
		}
	}

	ccproto.ShutdownOwner(b)
}

// isolatedAborted is the terminal event of an isolated query whose call was cancelled.
func (b *Bridge) isolatedAborted(model map[string]any) map[string]any {
	b.debugf("compact summary: aborted")

	return map[string]any{
		keyType: kindError, keyReason: stopAborted,
		kindError: newAssistantOutput(model, "", stopAborted, errOperationAborted.Error()),
	}
}

// isolatedError is the terminal event for err: aborted when the call was cancelled, the failure otherwise.
func (b *Bridge) isolatedError(ctx context.Context, model map[string]any, err error) map[string]any {
	if ctx.Err() != nil {
		return b.isolatedAborted(model)
	}

	return isolatedFailure(model, err.Error())
}

// isolatedReply is what an isolated query's frames added up to.
type isolatedReply struct {
	assistantText, finalText, errorText string
}

// isolatedOptions builds the process options of an isolated query: one turn, no session, no MCP, the given built-in
// tools.
func (b *Bridge) isolatedOptions(
	exe string, model, piContext, options map[string]any, tag, promptText string, tools, allowedTools []string,
) (opts ccproto.Options, onStderr func(chunk string), err error) {
	// D7: the most recent pending summary stands for the TypeScript's per-signal lookup.
	owner, ok := b.summarySessionFor()
	if !ok {
		owner = str(options["sessionId"])
	}

	cwd := b.sessionCwdFor(owner)
	cliModel := modelpolicy.ClaudeCodeModelID(str(model["id"]), b.longContext)
	effort := effortForReasoning(model, options["reasoning"])
	thinkingOff := thinkingDisabledForReasoning(model, options["reasoning"])
	b.debugf(
		"compact summary: spawn model=%s registeredModel=%v effort=%s thinkingDisabled=%t promptLen=%d",
		cliModel,
		model["id"],
		orDefault(effort),
		thinkingOff,
		len([]rune(promptText)),
	)

	if tools == nil {
		tools = []string{}
	}

	env, err := providerEnv(options)
	if err != nil {
		return ccproto.Options{}, nil, err
	}

	debugFile, onStderr := b.cliDebugOptions(tag)

	return ccproto.Options{
		Owner: b, Executable: exe, Cwd: cwd, Env: env, Model: cliModel, Effort: effort, ThinkingDisabled: thinkingOff,
		MaxTurns: 1, Tools: tools, ToolsSet: true, AllowedTools: allowedTools, SettingSourcesSet: true,
		Skills: []string{}, SystemPrompt: str(piContext["systemPrompt"]), SystemPromptSet: true, StrictMcpConfig: true,
		NoSessionPersistence: true, Settings: map[string]any{"autoMemoryEnabled": false}, DebugFile: debugFile,
	}, onStderr, nil
}

// assistantFrameText is the concatenated text blocks of an assistant frame.
func assistantFrameText(frame map[string]any) string {
	var text strings.Builder

	for _, block := range list(obj(frame[keyMessage])[keyContent]) {
		if bl := obj(block); str(bl[keyType]) == kindText {
			_, _ = text.WriteString(str(bl[kindText]))
		}
	}

	return text.String()
}

// takeResult records the final text or the failure of the result frame.
func (r *isolatedReply) takeResult(frame map[string]any) {
	if failure, failed := resultErrorText(frame); failed {
		r.errorText = failure

		return
	}

	if frame["subtype"] != subtypeOK {
		return
	}

	if r.finalText = str(frame[kindResult]); r.finalText == "" {
		r.finalText = r.assistantText
	}
}
