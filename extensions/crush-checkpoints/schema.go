// The types of everything checkpoints publishes: the report event, the live-file "checkpoints" object and the settings
// page. docs/ref/checkpoints.md describes them.

package crushcheckpoints

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
)

// Channels on the event bus. The crush extension relays the report and the pages into the live file.
const (
	// CheckpointsChannel carries checkpoint reports to the live file.
	CheckpointsChannel = "pig-crush:checkpoints"
	// CheckpointsRequest requests a fresh checkpoint report.
	CheckpointsRequest = "pig-crush:checkpoints:request" // asks for the report again
	// SettingsChannel carries the settings page, [settingspage.Channel].
	SettingsChannel = settingspage.Channel
	// SettingsRequest asks for the pages again, [settingspage.Request].
	SettingsRequest = settingspage.Request
)

// Names of what checkpoints puts into PiG: the custom message that tells the model, and the commands.
const (
	// MessageType identifies restoration messages.
	MessageType = "crush-checkpoints"
	// UndoCommand names the command that undoes a turn.
	UndoCommand = "undo"
	// RedoCommand names the command that reapplies a turn.
	RedoCommand = "redo"
	// RestoreCommand names the command that restores a checkpoint.
	RestoreCommand = "restore"
)

// Report is what the extension publishes on [CheckpointsChannel] and the crush extension writes as the live file's
// "checkpoints" object (frontend/internal/checkpoints reads it). Times are Unix milliseconds, sizes are bytes.
type Report struct {
	// Enabled reports whether checkpoints are enabled.
	Enabled bool `json:"enabled"` // checkpoints on in the settings
	// Tools names the tracked tools.
	Tools []string `json:"tools"` // the tools whose changes are kept
	// Checkpoints are the turns an undo can restore, newest first, at most [MaxListed]; Older counts the rest.
	Checkpoints []Checkpoint `json:"checkpoints"`
	// Older counts checkpoints omitted from the report.
	Older int `json:"older,omitempty"`
	// Undone are the turns a redo can reapply, in the order redo takes them.
	Undone []Checkpoint `json:"undone"`
	// UndoneOlder counts undone turns omitted from the report.
	UndoneOlder int `json:"undoneOlder,omitempty"`
	// Size is the bytes of the files in Checkpoints, counted once per file per checkpoint.
	Size int64 `json:"size"`
}

// Checkpoint is the files one prompt changed.
type Checkpoint struct {
	// ID identifies the item.
	ID int `json:"id"`
	// Label describes the item to the user.
	Label string `json:"label"`
	// Time records the turn time in Unix milliseconds.
	Time int64 `json:"time"`
	// Size counts bytes.
	Size int64 `json:"size"`
	// Files lists the files in the checkpoint.
	Files []CheckpointFile `json:"files"`
	// Skipped are the files the prompt changed that were not kept, each with the reason.
	Skipped []SkippedFile `json:"skipped,omitempty"`
}

// SkippedFile is a file a tool changed that the store refused to keep: outside the workspace, too large, or not a
// regular file. Path is as the tool named it, relative to the workspace when inside it.
type SkippedFile struct {
	// Path names the file.
	Path string `json:"path"`
	// Reason explains why the file was skipped.
	Reason string `json:"reason"`
}

// CheckpointFile is one file of a checkpoint. Path is relative to the workspace when the file lies inside it. Change is
// "created", "modified", "deleted" or "unchanged" (the tool failed or changed nothing).
type CheckpointFile struct {
	// Path names the file.
	Path string `json:"path"`
	// Change describes how the file changed.
	Change string `json:"change"`
	// Size counts bytes.
	Size int64 `json:"size"`
	// Incomplete means the content the agent left could not be recorded, so the checkpoint cannot be restored.
	Incomplete bool `json:"incomplete,omitempty"`
	// Before and After are the paths of the kept contents before the prompt and as the agent left the file, which the
	// overlay diffs; absent for a file that did not exist or content that was not recorded.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field
