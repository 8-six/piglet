package crushclaudeagent

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/bridge"
)

// The bus of crush-web-tools, which owns web_search and web_fetch (docs/web-tools.md). When Claude Code ran one of its
// own web tools, the call reaches PiG as the PiG tool of the same name, and crush-web-tools asks here for the result
// instead of running it again.
const (
	webAskChannel    = "pig-crush:web:ask"
	webAnswerChannel = "pig-crush:web:answer"
)

// webAnswer mirrors crush-web-tools' Answer.
type webAnswer struct {
	ToolCallID string `json:"toolCallId"`
	Handled    bool   `json:"handled"`
	Pending    bool   `json:"pending,omitempty"`
	Text       string `json:"text,omitempty"`
	IsError    bool   `json:"isError,omitempty"`
}

// webAnswerer subscribes once to the asks of crush-web-tools and answers each: not handled for a call no Claude Code
// query made, else handled and pending at once, then Claude Code's result when it arrives.
func webAnswerer(b *bridge.Bridge) sdk.EventFunc {
	var once sync.Once

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		once.Do(func() {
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

		result, err := b.AwaitWebTool(context.Background(), id)

		switch {
		case err == nil:
			ans.Text, ans.IsError = result.Text, result.IsError
		case errors.Is(err, bridge.ErrNoWebCall):
			ans.Text, ans.IsError = "Claude Code is no longer running this call", true
		default:
			ans.Text, ans.IsError = err.Error(), true
		}

		_ = bus.Emit(webAnswerChannel, ans)
	}()

	return nil
}

func askedID(data any) string {
	var ask struct {
		ToolCallID string `json:"toolCallId"`
	}

	raw, err := json.Marshal(data)
	if err == nil {
		_ = json.Unmarshal(raw, &ask)
	}

	return ask.ToolCallID
}
