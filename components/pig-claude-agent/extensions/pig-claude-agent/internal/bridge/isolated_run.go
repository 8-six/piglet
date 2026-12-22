package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

// runIsolatedSummary runs the query and returns its one terminal event.
func (b *Bridge) runIsolatedSummary( //nolint:funlen // port of the reference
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

// readIsolatedFrames reads the process's frames until it ends.
func (b *Bridge) readIsolatedFrames( //nolint:gocognit // port of the reference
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
