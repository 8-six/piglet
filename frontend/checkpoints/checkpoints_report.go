package checkpoints

import (
	"strconv"

	"github.com/8-six/pig-crush/frontend/style"
)

// Data is the report. Times are Unix milliseconds, sizes are bytes. The zero value is no report.
type Data struct {
	Enabled bool     `json:"enabled"`
	Tools   []string `json:"tools"`
	// Checkpoints are the turns an undo can restore, newest first; Older counts those the report left out.
	Checkpoints []Checkpoint `json:"checkpoints"`
	Older       int          `json:"older,omitempty"`
	// Undone are the turns a redo can reapply, in the order redo takes them.
	Undone []Checkpoint `json:"undone"`
	Size   int64        `json:"size"`
}

// Checkpoint is the files one prompt changed.
type Checkpoint struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
	Time  int64  `json:"time"`
	Size  int64  `json:"size"`
	Files []File `json:"files"`
	// Skipped are the changed files that were not kept, with the reason.
	Skipped []Skipped `json:"skipped,omitempty"`
}

// Skipped is a file the extension refused to keep.
type Skipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// File is one file of a checkpoint; Change is created, modified, deleted or unchanged.
type File struct {
	Path   string `json:"path"`
	Change string `json:"change"`
	Size   int64  `json:"size"`
	// Incomplete means the content the agent left was not recorded, so the checkpoint cannot be restored.
	Incomplete bool `json:"incomplete,omitempty"`
	// Before and After are the paths of the kept contents before the prompt and as the agent left the file; "" for a
	// file that did not exist or content that was not recorded. The diff page reads them.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// Shown reports whether there is anything to list: the sidebar section appears with the first checkpoint.
func (d *Data) Shown() bool { return d != nil && d.Enabled && len(d.Checkpoints)+len(d.Undone) > 0 }

// Count is the number of checkpoints an undo can restore, including those the report left out.
func (d *Data) Count() int {
	if d == nil {
		return 0
	}

	return len(d.Checkpoints) + d.Older
}

// ByID is the checkpoint with that id among the listed and the undone ones, and whether it is undone.
func (d *Data) ByID(id int) (cp Checkpoint, undone, ok bool) {
	if d == nil {
		return Checkpoint{}, false, false
	}

	for _, c := range d.Checkpoints {
		if c.ID == id {
			return c, false, true
		}
	}

	for _, c := range d.Undone {
		if c.ID == id {
			return c, true, true
		}
	}

	return Checkpoint{}, false, false
}

// Summary is the sidebar's first line: "3 checkpoints · 12.0 KiB", and "· 1 undone" when a redo is waiting.
func (d *Data) Summary() string {
	line := Plural(d.Count(), "checkpoint") + " " + style.DetailSeparator + " " + Size(d.Size)

	if n := len(d.Undone); n > 0 {
		line += " " + style.DetailSeparator + " " + strconv.Itoa(n) + " undone"
	}

	return line
}
