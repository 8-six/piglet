package agents

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/modelpicker"
	"github.com/8-six/truffle/frontend/style"
)

// Data is the report. Times are Unix milliseconds. The zero value is no report.
type Data struct {
	// Mode is the active primary mode, [DefaultMode] without one.
	Mode          string `json:"mode"`
	CycleKey      string `json:"cycleKey"`
	MaxConcurrent int    `json:"maxConcurrent"`
	Modes         []Mode `json:"modes"`
	// Runs are the subagent runs, newest first.
	Runs []Run `json:"runs"`
}

// Mode is one agent definition; Role is primary, subagent or all.
type Mode struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Role        string   `json:"role"`
	Model       string   `json:"model"`
	Thinking    string   `json:"thinking"`
	Tools       []string `json:"tools"`
	Denied      []string `json:"denied"`
	MaxTurns    int      `json:"maxTurns"`
	Source      string   `json:"source"`
	Active      bool     `json:"active"`
}

// Run is one subagent run; Status is queued, running, done, failed or stopped.
type Run struct {
	ID          string `json:"id"`
	Mode        string `json:"mode"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Model       string `json:"model"`
	Thinking    string `json:"thinking"`
	Started     int64  `json:"started"`
	Ended       int64  `json:"ended"`
	Tool        string `json:"tool"`
	Turns       int    `json:"turns"`
	MaxTurns    int    `json:"maxTurns"`
	Tokens      int    `json:"tokens"`
	Output      int    `json:"output"`
	Background  bool   `json:"background"`
	Branch      string `json:"branch"`
	Worktree    string `json:"worktree"`
	Prompt      string `json:"prompt"`
	Error       string `json:"error"`
	Report      string `json:"report"`
}

// The statuses of a run.
const (
	Queued  = "queued"
	Running = "running"
	Done    = "done"
	Failed  = "failed"
)

// Active is how many runs are queued or running.
func (d *Data) Active() int {
	if d == nil {
		return 0
	}

	n := 0

	for _, r := range d.Runs {
		if r.Live() {
			n++
		}
	}

	return n
}

// Foreground reports whether a run the main session waits on is queued or running, which ctrl+b can move to the
// background.
func (d *Data) Foreground() bool {
	return d != nil && slices.ContainsFunc(d.Runs, func(r Run) bool { return r.Live() && !r.Background })
}

// Summary is the one-line summary of the runs: "mode plan · 1 running", "mode default · 3 runs" or "no runs".
func (d *Data) Summary() string {
	line := "mode " + d.Mode

	switch active := d.Active(); {
	case active > 0:
		line += " " + style.DetailSeparator + " " + strconv.Itoa(active) + " running"
	case len(d.Runs) > 0:
		line += " " + style.DetailSeparator + " " + Plural(len(d.Runs), "run")
	default:
	}

	return line
}

// Primaries are the modes the main session can switch to.
func (d *Data) Primaries() []Mode {
	var out []Mode

	for _, m := range d.Modes {
		if m.Primary() {
			out = append(out, m)
		}
	}

	return out
}

// Primary reports whether the main session can switch to the mode.
func (m Mode) Primary() bool { return m.Role == "primary" || m.Role == "all" }

// Subagent reports whether a subagent can run the mode.
func (m Mode) Subagent() bool { return m.Role != "primary" }

// Live reports whether the run is queued or running, so it can be stopped.
func (r Run) Live() bool { return r.Status == Queued || r.Status == Running }

// Elapsed is the time the run took, or has taken so far; zero for a run that has not started.
func (r Run) Elapsed(now time.Time) time.Duration {
	switch {
	case r.Started <= 0:
		return 0
	case r.Ended > 0:
		return max(time.UnixMilli(r.Ended).Sub(time.UnixMilli(r.Started)), 0)
	default:
		return max(now.Sub(time.UnixMilli(r.Started)), 0)
	}
}

// Plural is "1 run" or "2 runs".
func Plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}

// Tokens is a token count as 512, 12.3k or 1.2M; "" for none.
func Tokens(n int) string {
	if n <= 0 {
		return ""
	}

	return format.Tokens(n)
}

// ModelName is the model without its provider, "default" when the run inherits it, with the thinking level after a dot.
func ModelName(model, thinking string) string {
	if i := strings.LastIndex(model, "/"); i >= 0 {
		model = model[i+1:]
	}

	if model == "" {
		model = "default"
	}

	if thinking != "" && thinking != "off" {
		model += style.DetailSeparator + modelpicker.Capitalise(thinking)
	}

	return model
}
