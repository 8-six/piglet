package crushcheckpoints

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-checkpoints/internal/store"
)

// MaxListed is the most checkpoints the report lists; the live file stays small however long the session is.
const MaxListed = 50

// publish emits the report on the event bus when it changed since the last one.
func (c *checkpoints) publish(ctx sdk.Context) {
	c.mu.Lock()
	st, cfg := c.store, c.settings
	c.mu.Unlock()

	var sum store.Summary
	if st != nil {
		sum = st.Summary()
	}

	body, err := json.Marshal(reportOf(sum, cfg.Enabled && st != nil, cfg.Tools, ctx.Cwd()))
	if err != nil {
		return
	}

	c.mu.Lock()
	same := bytes.Equal(c.last, body)
	c.last = body
	c.mu.Unlock()

	if same {
		return
	}

	// Events are best effort; without the bus the panel stays empty.
	_ = ctx.Events().Emit(CheckpointsChannel, json.RawMessage(body))
}

// forget drops the last report, so the next publish goes out even when nothing changed.
func (c *checkpoints) forget() {
	c.mu.Lock()
	c.last = nil
	c.mu.Unlock()
}

// reportOf is the published shape of a summary, newest checkpoint first.
func reportOf(sum store.Summary, enabled bool, tools []string, cwd string) Report {
	r := Report{Enabled: enabled, Tools: tools, Checkpoints: []Checkpoint{}, Undone: []Checkpoint{}}

	if r.Tools == nil {
		r.Tools = []string{}
	}

	for _, t := range slices.Backward(sum.Turns) {
		r.Size += t.Size

		if len(r.Checkpoints) < MaxListed {
			r.Checkpoints = append(r.Checkpoints, checkpointOf(t, cwd))
		} else {
			r.Older++
		}
	}

	for _, t := range sum.Undone {
		if len(r.Undone) < MaxListed {
			r.Undone = append(r.Undone, checkpointOf(t, cwd))
		} else {
			r.UndoneOlder++
		}
	}

	return r
}

func checkpointOf(t store.TurnInfo, cwd string) Checkpoint {
	cp := Checkpoint{
		ID: t.ID, Label: t.Label, Time: t.Time.UnixMilli(), Size: t.Size, Files: make([]CheckpointFile, 0, len(t.Files)),
	}

	for _, f := range t.Files {
		cp.Files = append(cp.Files, CheckpointFile{
			Path: relPath(cwd, f.Path), Change: string(f.Change), Size: f.Size, Incomplete: f.Incomplete,
			Before: f.Before, After: f.After,
		})
	}

	for _, k := range t.Skipped {
		cp.Skipped = append(cp.Skipped, SkippedFile{Path: relPath(cwd, k.Path), Reason: k.Reason})
	}

	return cp
}
