package crushagents

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

const (
	// MaxListed is the most runs the report lists; the live file stays small however long the session is.
	MaxListed = 50
	// ReportRunes is the longest run report kept in the live file.
	ReportRunes = 4000
	// PromptRunes is the longest task prompt kept in the live file.
	PromptRunes = 1000
)

// publish emits the report on the event bus when it changed since the last one. It runs from any goroutine: a run
// changes state outside every handler. Without a context of the main session, or when that session is gone, it does
// nothing.
func (a *agents) publish() {
	defer func() { _ = recover() }() // the session was replaced or reloaded: nothing to publish to

	ctx, ok := a.context()
	if !ok {
		return
	}

	body, err := json.Marshal(a.report())
	if err != nil {
		return
	}

	a.mu.Lock()
	same := bytes.Equal(a.last, body)
	a.last = body
	a.mu.Unlock()

	if same {
		return
	}

	// Events are best effort; without the bus the panel stays empty.
	_ = ctx.Events().Emit(AgentsChannel, json.RawMessage(body))
}

// forget drops the last report, so the next publish goes out even when nothing changed.
func (a *agents) forget() {
	a.mu.Lock()
	a.last = nil
	a.mu.Unlock()
}

// report is the published state: the modes, the active one marked, and the runs newest first.
func (a *agents) report() Report {
	cfg := a.settingsNow()
	current := a.primary.CurrentName()

	return Report{
		Mode: current, CycleKey: cfg.CycleKey, MaxConcurrent: cfg.Subagents.MaxConcurrent,
		Modes: modeInfos(a.catalogNow().All(), current), Runs: runInfos(a.registry.Snapshots()),
	}
}

// modeInfos are the modes as published, the one named current marked active.
func modeInfos(modes []mode.Mode, current string) []ModeInfo {
	out := make([]ModeInfo, 0, len(modes))

	for _, m := range modes {
		out = append(out, ModeInfo{
			Name: m.Name, Description: m.Description, Role: string(m.Role), Model: m.Model, Thinking: m.Thinking,
			Tools: m.Tools, Denied: m.DisallowedTools, MaxTurns: m.MaxTurns, Source: m.Source,
			Active: mode.Key(m.Name) == mode.Key(current),
		})
	}

	return out
}

// runInfos are the runs as published, newest first, at most [MaxListed].
func runInfos(snaps []subagent.Snapshot) []RunInfo {
	out := make([]RunInfo, 0, min(len(snaps), MaxListed))

	for _, s := range slices.Backward(snaps) {
		if len(out) == MaxListed {
			break
		}

		out = append(out, runInfo(s))
	}

	return out
}

func runInfo(s subagent.Snapshot) RunInfo {
	r := RunInfo{
		ID: s.ID, Mode: s.Mode, Description: s.Description, Status: string(s.Status), Model: s.Model,
		Thinking: s.Thinking, Started: millis(s.Started), Ended: millis(s.Ended), Tool: s.CurrentTool,
		Turns: s.Turns, MaxTurns: s.MaxTurns, Tokens: s.Tokens, Output: s.Output, Background: s.Background,
		Prompt: cut(s.Prompt, PromptRunes), Report: cut(s.Result, ReportRunes),
	}

	if s.Worktree != nil {
		r.Branch, r.Worktree = s.Worktree.Branch, s.Worktree.Path
	}

	if s.Err != nil {
		r.Error = s.Err.Error()
	}

	return r
}

// millis is t as Unix milliseconds, 0 for the zero time.
func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}

	return t.UnixMilli()
}

// cut is s without surrounding space, cut to n runes with an ellipsis.
func cut(s string, n int) string {
	s = strings.TrimSpace(s)

	if r := []rune(s); len(r) > n {
		return string(r[:n]) + glyphEllipsis
	}

	return s
}
