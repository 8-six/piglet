package crushcheckpoints

import (
	"fmt"
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// sessionStart loads the settings, opens the session's store, announces the settings page and publishes the report.
func sessionStart(c *checkpoints) sdk.EventFunc {
	var once sync.Once

	announce := announcer()

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		c.refresh(ctx)
		announce(ctx)

		once.Do(func() {
			_, _ = ctx.Events().On(CheckpointsRequest, func(ctx sdk.Context, _ any) error {
				c.forget()
				c.publish(ctx)

				return nil
			})
		})

		c.publish(ctx)

		return noResult()
	}
}

// input keeps the prompt, to label the turn it starts.
func input(c *checkpoints) sdk.EventFunc {
	return func(_ sdk.Context, data map[string]any) (any, error) {
		prompt, _ := data["text"].(string) //nolint:revive // no text is no label
		c.setLabel(prompt)

		return noResult()
	}
}

// agentStart opens a turn: the files changed until the next one belong to it.
func agentStart(c *checkpoints) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		c.refresh(ctx)
		c.beginTurn()

		return noResult()
	}
}

// toolCall keeps a tracked tool's file as it is before the tool runs; a failure warns and lets the tool run.
func toolCall(c *checkpoints) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		tool, _ := data["toolName"].(string) //nolint:revive // no name is no tracked tool

		st := c.tracked(tool)
		if st == nil {
			return noResult()
		}

		path := pathOf(ctx, data)
		if path == "" {
			return noResult()
		}

		turn, err := st.Before(path)
		c.startCall(callID(ctx, data), turn)

		if err != nil && ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("checkpoints: no checkpoint for %s: %v", path, err), "warning")
		}

		c.publish(ctx)

		return noResult()
	}
}

// toolResult records what a tracked tool left in its file, for the conflict check on undo.
func toolResult(c *checkpoints) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		tool, _ := data["toolName"].(string) //nolint:revive // no name is no tracked tool

		st := c.tracked(tool)
		if st == nil {
			return noResult()
		}

		path := pathOf(ctx, data)
		if path == "" {
			return noResult()
		}

		err := st.After(c.endCall(callID(ctx, data)), path)
		if err != nil && ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("checkpoints: incomplete checkpoint for %s: %v", path, err), "warning")
		}

		c.publish(ctx)

		return noResult()
	}
}

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}

// callID is the id of the tool call an event is about.
func callID(ctx sdk.Context, data map[string]any) string {
	id, _ := data["toolCallId"].(string) //nolint:revive // no id falls back to the context's
	if id == "" {
		id = ctx.ToolCallID()
	}

	return id
}
