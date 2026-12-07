package store

import (
	"io/fs"
	"time"
)

// File is one file in a turn.
type File struct {
	// Path is the file's absolute path.
	Path string `json:"path"`
	// Before is the hash of the content before the turn first touched the file; empty when it did not exist.
	Before string `json:"before"`
	// After is the hash the agent last left; empty when it deleted the file or never wrote it.
	After string `json:"after"`
	// Incomplete means the after state could not be recorded, so the turn cannot be restored.
	Incomplete bool `json:"incomplete,omitempty"`
	// BeforeMode records the original file mode.
	BeforeMode fs.FileMode `json:"beforeMode,omitempty"`
	// AfterMode records the resulting file mode.
	AfterMode fs.FileMode `json:"afterMode,omitempty"`
}

// Skip is a file a tool changed that the store refused to keep, with the reason shown to the user.
type Skip struct {
	// Path is the file's absolute path as the tool named it.
	Path string `json:"path"`
	// Reason explains why the file was skipped.
	Reason string `json:"reason"`
}

// Turn is the files one prompt changed.
type Turn struct {
	// ID numbers turns from 1 in the order they began.
	ID int `json:"id"`
	// Label is the start of the prompt, one line.
	Label string `json:"label"`
	// Time is when the turn began.
	Time time.Time `json:"time"`
	// Files are the files the turn changed, in the order it first touched them.
	Files []File `json:"files"`
	// Skipped are the files the turn changed that were not kept.
	Skipped []Skip `json:"skipped,omitempty"`
}

// empty reports whether the turn recorded nothing at all.
func (t Turn) empty() bool { return len(t.Files) == 0 && len(t.Skipped) == 0 }
