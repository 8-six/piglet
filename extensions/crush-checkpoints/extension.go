// Package crushcheckpoints is the crush-checkpoints extension of pig-crush: file checkpoints: it keeps the content of
// every file the agent's edit and write tools change, grouped by prompt, so undo puts the files of the last prompt back
// and redo reapplies them. It owns the "Checkpoints" settings page and publishes its list for the live file. It
// descends from pigpen's pig-checkpoints. This file only wires the SDK surfaces; the store is in internal/store.
package crushcheckpoints

import (
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Extension is the factory PiG calls. It keeps a checkpoint of every file the agent's edit and write tools change and
// registers the undo, redo and restore commands that put them back.
func Extension() *sdk.Extension {
	e := sdk.New("crush-checkpoints")

	c := &checkpoints{}

	e.OnEvent(sdk.EventSessionStart, sessionStart(c))
	e.OnEvent(sdk.EventInput, input(c))
	e.OnEvent(sdk.EventAgentStart, agentStart(c))
	e.OnEvent(sdk.EventToolCall, toolCall(c))
	e.OnEvent(sdk.EventToolResult, toolResult(c))
	e.RegisterCommand(UndoCommand, sdk.CommandOptions{
		Description:            undoDescription,
		Handler:                undoCommand(c),
		GetArgumentCompletions: forceCompletions,
	})
	e.RegisterCommand(RedoCommand, sdk.CommandOptions{
		Description:            redoDescription,
		Handler:                redoCommand(c),
		GetArgumentCompletions: forceCompletions,
	})
	e.RegisterCommand(RestoreCommand, sdk.CommandOptions{
		Description:            restoreDescription,
		Handler:                restoreCommand(c),
		GetArgumentCompletions: restoreCompletions(c),
	})
	e.MessageRenderer(MessageType, messageRenderer)

	return e
}
