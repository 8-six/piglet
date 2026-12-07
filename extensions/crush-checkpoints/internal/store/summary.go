package store

import (
	"slices"
	"time"
)

// Change is what a turn did to one file.
type Change string

// The changes a [FileInfo] reports.
const (
	// Created marks a file created by the turn.
	Created Change = "created"
	// Modified marks a file changed by the turn.
	Modified Change = "modified"
	// Deleted marks a file removed by the turn.
	Deleted Change = "deleted"
	// Unchanged marks a file left unchanged.
	Unchanged Change = "unchanged"
)

// FileInfo is one file of a turn as the UI lists it.
type FileInfo struct {
	// Path is the file's absolute path.
	Path string
	// Change is what the turn did to the file.
	Change Change
	// Size is the bytes of the content the agent left, or of the content it removed for a deleted file.
	Size int64
	// Incomplete means the content the agent left could not be recorded, so the turn cannot be restored.
	Incomplete bool
	// Before and After are the kept contents before the turn and as the agent left the file, as paths of the store's
	// blobs; "" for a file that did not exist, and After "" too when the content was not recorded. A diff reads them.
	Before, After string
}

// TurnInfo is a turn as the UI lists it.
type TurnInfo struct {
	// ID identifies the turn.
	ID int
	// Label contains the prompt label.
	Label string
	// Time records when the turn began.
	Time time.Time
	// Files lists the files in the turn.
	Files []FileInfo
	// Skipped are the files the turn changed that were not kept, with the reason.
	Skipped []Skip
	// Size is the sum of the files' sizes.
	Size int64
}

// Summary is the turns an undo can restore or pass (those with files or skipped files), oldest first.
//
// Undone is the turns a redo can reapply, in the order redo takes them (the newest undo first).
type Summary struct {
	// Turns lists available turns oldest first.
	Turns []TurnInfo
	// Undone lists turns in redo order.
	Undone []TurnInfo
}

// Summary lists the turns with changes and the undone ones, with the size and change of each file.
func (s *Store) Summary() Summary {
	s.mu.Lock()
	defer s.mu.Unlock()

	var out Summary

	for _, t := range s.idx.Turns {
		if !t.empty() {
			out.Turns = append(out.Turns, s.info(t))
		}
	}

	for _, t := range slices.Backward(s.idx.Redo) {
		out.Undone = append(out.Undone, s.info(t))
	}

	return out
}

// info describes t. The caller holds mu.
func (s *Store) info(t Turn) TurnInfo {
	out := TurnInfo{
		ID: t.ID, Label: t.Label, Time: t.Time, Files: make([]FileInfo, 0, len(t.Files)), Skipped: slices.Clone(t.Skipped),
	}

	for _, f := range t.Files {
		fi := FileInfo{
			Path: f.Path, Change: changeOf(f), Size: s.size(f.After), Incomplete: f.Incomplete,
			Before: s.blobPath(f.Before), After: s.blobPath(f.After),
		}
		if f.Incomplete {
			fi.After = ""
		}

		if f.After == absent {
			fi.Size = s.size(f.Before)
		}

		out.Files = append(out.Files, fi)
		out.Size += fi.Size
	}

	return out
}

func changeOf(f File) Change {
	switch {
	case f.Before == f.After:
		return Unchanged
	case f.Before == absent:
		return Created
	case f.After == absent:
		return Deleted
	default:
		return Modified
	}
}
