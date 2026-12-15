package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/modelpolicy"
)

// IsolatedStream serves a one-off query (pi's compaction, branch-summary and AskClaude calls) on its own
// persistSession:false Claude Code process, with no session sync, no MCP server and no touch of the bridge's session
// state. tools and allowedTools are Claude Code's built-in tool set for the process: nil tools means none. ctx is the
// call's cancellation. A failure is the stream's one error event.
func (b *Bridge) IsolatedStream(
	ctx context.Context, host Host, model, piContext, options map[string]any, tag string, tools, allowedTools []string,
) (*sdk.ModelEventStream, error) {
	stream := sdk.CreateAssistantMessageEventStream()

	b.queries.Go(func() {
		stream.Push(b.runIsolatedSummary(ctx, host, model, piContext, options, tag, tools, allowedTools))
	})

	return stream, nil
}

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

	prompt, _ := extractUserPrompt(messages)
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

// isolatedPrompt picks the summarization prompt out of the call's messages.
func isolatedPrompt(messages []map[string]any, options map[string]any) (string, error) {
	// Any one-off summarizer call (cacheRetention "none") may appear in a future pi release, so route on the marker;
	// other calls must match the compaction shape.
	if str(options["cacheRetention"]) != valueNone {
		return extractIsolatedSummaryPrompt(messages)
	}

	prompt, _ := extractUserPrompt(messages)
	if prompt == "" {
		return "", errOneOffPrompt
	}

	return prompt, nil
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
		Owner:      b,
		Executable: exe, Cwd: cwd, Env: env, Model: cliModel, Effort: effort, ThinkingDisabled: thinkingOff, MaxTurns: 1,
		Tools: tools, ToolsSet: true, AllowedTools: allowedTools,
		SettingSourcesSet: true, Skills: []string{},
		SystemPrompt: str(piContext["systemPrompt"]), SystemPromptSet: true,
		StrictMcpConfig: true, NoSessionPersistence: true,
		Settings: map[string]any{"autoMemoryEnabled": false}, DebugFile: debugFile,
	}, onStderr, nil
}

// runIsolatedSummary runs the query and returns its one terminal event. A panic becomes an error event, never an
// escape.
//
//nolint:funlen // port of the reference; its control flow stays comparable
func (b *Bridge) runIsolatedSummary(
	ctx context.Context, host Host, model, piContext, options map[string]any, tag string, tools, allowedTools []string,
) (event map[string]any) {
	defer func() {
		if r := recover(); r != nil {
			b.debugf("isolated: recovered from panic: %v\n%s", r, debug.Stack())
			event = isolatedFailure(model, fmt.Sprintf("%v: %v", errInternal, r))
		}
	}()

	// PiG delivers the summarization prompt folded into a leading system message (issue #106): restore the prompt and
	// tools fields; the prompt still reaches Claude Code as its system prompt.
	piContext = convert.ToBridgeContext(piContext)

	promptText, err := isolatedPrompt(messagesOf(piContext), options)
	if err != nil {
		return isolatedFailure(model, err.Error())
	}

	exe, err := b.resolveExecutable(ctx, host)
	if err != nil {
		return b.isolatedError(ctx, model, err)
	}

	opts, onStderr, err := b.isolatedOptions(exe, model, piContext, options, tag, promptText, tools, allowedTools)
	if err != nil {
		return isolatedFailure(model, err.Error())
	}
	// The process lives no longer than this call, so the call's abort also stops its start-up.
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	client, err := b.deps.Spawn(runCtx, opts, ccproto.Handlers{OnStderr: onStderr})
	if err != nil {
		return b.isolatedError(ctx, model, fmt.Errorf("start Claude Code: %w", err))
	}

	var writer sync.WaitGroup

	writeErr := make(chan error, 1)

	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()

		err := client.Close(closeCtx)
		if err != nil {
			b.debugf("isolated: closing Claude Code: %v", err)
		}

		writer.Wait()
	}()

	writer.Go(func() { b.writeIsolatedPrompt(client, promptText, writeErr) })

	reply, early := b.readIsolatedFrames(ctx, client, writeErr, model)
	if early != nil {
		return early
	}

	// ctx and the closed frames can be ready together; the abort wins either way.
	if ctx.Err() != nil {
		return b.isolatedAborted(model)
	}

	return b.isolatedResult(model, reply)
}

// writeIsolatedPrompt sends the prompt to the process and closes its input; a write failure goes to writeErr.
func (b *Bridge) writeIsolatedPrompt(client ccproto.Client, promptText string, writeErr chan<- error) {
	defer b.recoverHandler("isolated writer")

	err := client.WriteUser(userMessage([]any{map[string]any{keyType: kindText, kindText: promptText}}, ""))
	if err != nil {
		writeErr <- fmt.Errorf("write user message: %w", err)

		return
	}

	err = client.EndInput()
	if err != nil {
		b.debugf("isolated: closing Claude Code stdin: %v", err)
	}
}

// isolatedReply is what an isolated query's frames added up to.
type isolatedReply struct {
	assistantText, finalText, errorText string
}

// readIsolatedFrames reads the process's frames until it ends. A non-nil event is the terminal event of a query that
// was aborted, failed to write, or died.
//
//nolint:gocognit // port of the reference; its control flow stays comparable
func (b *Bridge) readIsolatedFrames(
	ctx context.Context, client ccproto.Client, writeErr <-chan error, model map[string]any,
) (reply isolatedReply, early map[string]any) {
	gotResult := false
	frames := client.Frames()

	for {
		var raw []byte

		select {
		case <-ctx.Done():
			b.killClient(ctx, client)

			return reply, b.isolatedAborted(model)
		case err := <-writeErr:
			return reply, isolatedFailure(model, err.Error())
		case r, open := <-frames:
			if !open {
				err := b.awaitExit(ctx, client)
				if err != nil {
					return reply, isolatedFailure(model, err.Error())
				}

				return reply, nil
			}

			raw = r
		}

		var frame map[string]any

		err := json.Unmarshal(raw, &frame)
		if err != nil {
			b.debugf("isolated: skipping malformed frame: %v", err)

			continue
		}

		switch str(frame[keyType]) {
		case kindAssistant:
			reply.assistantText += assistantFrameText(frame)
		case kindResult:
			if gotResult {
				continue
			}

			gotResult = true

			b.logServedContextWindow("compact summary", frame, model)
			reply.takeResult(frame)
		default:
			// Other frames carry nothing the summary needs.
		}
	}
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

// isolatedResult is the terminal event for a finished isolated query.
func (b *Bridge) isolatedResult(model map[string]any, reply isolatedReply) map[string]any {
	text := reply.finalText
	if text == "" {
		text = reply.assistantText
	}

	errorText := reply.errorText
	if errorText != "" || strings.TrimSpace(text) == "" {
		if errorText == "" {
			errorText = "Claude Code summary returned empty text"
		}

		b.debugf("compact summary: error %s", errorText)

		return isolatedFailure(model, errorText)
	}

	b.debugf("compact summary: done textLen=%d", len([]rune(text)))

	return map[string]any{
		keyType: eventDone, keyReason: stopStop, keyMessage: newAssistantOutput(model, text, stopStop, ""),
	}
}
