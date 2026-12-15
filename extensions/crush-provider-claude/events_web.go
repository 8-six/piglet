package crushproviderclaude

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/webbus"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
)

// The bus of crush-web-tools, which owns web_search and web_fetch (docs/ref/web-tools.md). When Claude Code ran one of
// its
// own web tools, the call reaches PiG as the PiG tool of the same name, and crush-web-tools asks here for the result
// instead of running it again. The messages are crush-shared/webbus's, the same types crush-web-tools reads.
const (
	webAskChannel    = webbus.AskChannel
	webAnswerChannel = webbus.AnswerChannel
)

// webAnswer is the answer crush-web-tools reads.
type webAnswer = webbus.Answer

// webAnswerer subscribes once to the asks of crush-web-tools and answers each: not handled for a call no Claude Code
// query made, else handled and pending at once, then Claude Code's result when it arrives.
func webAnswerer(b *bridge.Bridge) sdk.EventFunc {
	var once sync.Once

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		once.Do(func() {
			// Events are best effort; without the bus the panel stays empty.
			_, _ = ctx.Events().On(webAskChannel, func(ctx sdk.Context, data any) error {
				return answerWebAsk(ctx.Events(), b, askedID(data))
			})
		})

		return nil, nil
	}
}

// emitter is the part of the event bus an answer needs.
type emitter interface {
	Emit(channel string, data any) error
}

func answerWebAsk(bus emitter, b *bridge.Bridge, id string) error {
	if id == "" || !b.HasWebCall(id) {
		return bus.Emit(webAnswerChannel, webAnswer{ToolCallID: id}) //nolint:wrapcheck // the bus's own error
	}

	err := bus.Emit(webAnswerChannel, webAnswer{ToolCallID: id, Handled: true, Pending: true})
	if err != nil {
		return err //nolint:wrapcheck // the bus's own error
	}

	go func() {
		ans := webAnswer{ToolCallID: id, Handled: true}

		ctx, cancel := context.WithTimeout(context.Background(), webResultTimeout)
		defer cancel()

		result, err := b.AwaitWebTool(ctx, id)

		switch {
		case err == nil:
			ans.Text, ans.IsError = result.Text, result.IsError
		case errors.Is(err, bridge.ErrNoWebCall):
			ans.Text, ans.IsError = "Claude Code is no longer running this call", true
		default:
			ans.Text, ans.IsError = err.Error(), true
		}

		_ = bus.Emit(webAnswerChannel, ans) // events are best effort; without the bus the panel stays empty
	}()

	return nil
}

// webResultTimeout bounds the wait for Claude Code's result; crush-web-tools gives up after the same time.
const webResultTimeout = 2 * time.Minute

func askedID(data any) string {
	var ask webbus.Ask

	raw, err := json.Marshal(data)
	if err == nil {
		_ = json.Unmarshal(raw, &ask) // malformed input keeps the zero value
	}

	return ask.ToolCallID
}
