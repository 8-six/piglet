// Package journal records, in the session itself, the work that would die with the process: subagent runs, background
// bash jobs and the running turn. A later process replays the records to find what a restart cut off.
//
// It does not import the SDK: the records are written by their owners and read from the entries of a session branch.
package journal

import (
	"encoding/json"
	"slices"
	"strings"
	"sync/atomic"
)

// EntryType is the custom session entry that holds one [Record].
const EntryType = "pig-durable"

// The kinds of a [Record].
const (
	KindAgent    = "agent"
	KindJob      = "job"
	KindTurn     = "turn"
	KindRecovery = "recovery"
)

// The states of the work a record describes. A subagent record also carries the statuses of its run.
const (
	StatusRunning = "running"
	StatusQueued  = "queued"
	StatusDone    = "done"
	StatusFailed  = "failed"
	StatusStopped = "stopped"
	// StatusLost is a background job a restart ended: it is never run again.
	StatusLost = "lost"
)

// Record is one state of one piece of work. The newest record of a kind and ID wins.
type Record struct {
	Kind   string `json:"kind"`
	ID     string `json:"id,omitempty"`
	Status string `json:"status,omitempty"`

	// Agent is set on agent records.
	Agent *Agent `json:"agent,omitempty"`
	// Job is set on job records.
	Job *Job `json:"job,omitempty"`
	// Attempts counts, on a recovery record, the automatic recoveries since a run last settled.
	Attempts int `json:"attempts,omitempty"`
}

// Agent is what it takes to show a subagent run again and to continue its session.
type Agent struct {
	Mode        string `json:"mode"`
	Description string `json:"description,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	Model       string `json:"model,omitempty"`
	Thinking    string `json:"thinking,omitempty"`
	SessionFile string `json:"sessionFile,omitempty"`
	Result      string `json:"result,omitempty"`
	Error       string `json:"error,omitempty"`
	Depth       int    `json:"depth,omitempty"`
	Turns       int    `json:"turns,omitempty"`
	Background  bool   `json:"background,omitempty"`
	// Policy and Worktree are the run's permission policy and worktree, as their packages encode them.
	Policy   json.RawMessage `json:"policy,omitempty"`
	Worktree json.RawMessage `json:"worktree,omitempty"`
}

// Job is what is left to say about a background command after the process that ran it is gone.
type Job struct {
	Command string `json:"command"`
	Log     string `json:"log"`
	PID     int    `json:"pid,omitempty"`
	Exit    int    `json:"exit,omitempty"`
}

// Gate stops writes while a session shuts down, so that work ended by the shutdown itself stays recorded as running
// and is offered again. The zero value is open; it is safe for concurrent use.
type Gate struct{ shut atomic.Bool }

// Close stops writes.
func (g *Gate) Close() { g.shut.Store(true) }

// Open allows writes again.
func (g *Gate) Open() { g.shut.Store(false) }

// Closed reports whether writes are stopped.
func (g *Gate) Closed() bool { return g.shut.Load() }

// State is what a branch says about the work of its session.
type State struct {
	// Agents and Jobs hold the newest record of each, in the order they first appeared.
	Agents, Jobs []Record
	// TurnRunning reports that a run of the main agent started and never settled.
	TurnRunning bool
	// Attempts is the newest recovery record's count.
	Attempts int

	delivered []string // the texts a report may already stand in
}

// Replay reads the records of a branch, oldest entry first. Entries that are not records are only looked at for the
// reports they delivered; a malformed record is skipped.
func Replay(entries []map[string]any) State {
	var state State

	for _, entry := range entries {
		switch entry["type"] {
		case "custom":
			if entry["customType"] == EntryType {
				state.apply(entry["data"])
			}
		case "custom_message":
			state.delivered = append(state.delivered, texts(entry["content"])...)
		case "message":
			message, _ := entry["message"].(map[string]any)
			if message["role"] == "toolResult" {
				state.delivered = append(state.delivered, texts(message["content"])...)
			}

			// A complete reply ends the turn even when the process went away before the settled marker was written.
			if message["role"] == "assistant" && message["stopReason"] == "stop" {
				state.TurnRunning = false
			}
		default: // other entries deliver nothing
		}
	}

	return state
}

// Delivered reports whether a message or tool result on the branch starts a report with prefix, such as
// "Subagent explore-X-1 (": a finished run or job whose report is not there never reached the model.
func (s *State) Delivered(prefix string) bool {
	return slices.ContainsFunc(s.delivered, func(text string) bool { return strings.HasPrefix(text, prefix) })
}

func (s *State) apply(data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}

	var record Record
	if json.Unmarshal(raw, &record) != nil {
		return
	}

	switch record.Kind {
	case KindAgent:
		if record.Agent != nil {
			s.Agents = upsert(s.Agents, record)
		}
	case KindJob:
		if record.Job != nil {
			s.Jobs = upsert(s.Jobs, record)
		}
	case KindTurn:
		s.TurnRunning = record.Status == StatusRunning
	case KindRecovery:
		s.Attempts = record.Attempts
	default: // a kind a newer version wrote
	}
}

// Unfinished reports whether the record's work had not ended when it was written.
func (r Record) Unfinished() bool { return r.Status == StatusRunning || r.Status == StatusQueued }

func upsert(records []Record, record Record) []Record {
	at := slices.IndexFunc(records, func(r Record) bool { return r.ID == record.ID })
	if at < 0 {
		return append(records, record)
	}

	records[at] = record

	return records
}

// texts are the strings of a message's content: the content itself, or its text blocks.
func texts(content any) []string {
	if text, ok := content.(string); ok {
		return []string{text}
	}

	blocks, _ := content.([]any)

	var out []string

	for _, block := range blocks {
		if m, ok := block.(map[string]any); ok {
			if text, ok := m["text"].(string); ok {
				out = append(out, text)
			}
		}
	}

	return out
}
