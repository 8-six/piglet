// Package livefile reads the live file truffle-core writes for a session: the work, the usage and the state the
// frontend shows beside PiG's footer.
package livefile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/ctxwindow"
	"github.com/8-six/truffle/frontend/modelpicker"
	"github.com/8-six/truffle/frontend/prune"
	"github.com/8-six/truffle/frontend/quota"
	"github.com/8-six/truffle/frontend/report"
	"github.com/8-six/truffle/frontend/settings"
	"github.com/8-six/truffle/frontend/style"
)

const percentOf = 100

func contextFigures(u fe.ContextUsage, guess bool) (percent, figures string, fill float64) {
	if u.Unknown || u.ContextWindow <= 0 {
		return dash, "", 0
	}

	return estimate(fmt.Sprintf("%d%%", int(u.Percent)), guess),
		estimate(style.Compact(u.Tokens), guess) + "/" + style.Compact(u.ContextWindow), u.Percent
}

// bar is a full-width bar filled to percent with the shared threshold colours over a dim track.
func bar(p style.Palette, percent float64, width int) string {
	return style.Bar(p, percent, width, style.LimitToken(percent))
}

// Live is what the frontend needs beyond PiG's footer.
type Live struct {
	// UpdatedAt is when it was written, Unix nanoseconds.
	UpdatedAt int64 `json:"updatedAt"`
	// Quota is the current provider's quota as published on truffle:quota; nil when there is none.
	Quota *quota.Data `json:"quota,omitempty"`
	// Tasks is the to-do list of truffle-core's todo tool.
	Tasks []Task `json:"todos,omitempty"`
	// Git is the working tree's state; nil outside a repository.
	Git *Git `json:"git,omitempty"`
	// Streaming is the message being streamed; nil between messages.
	Streaming *Streaming `json:"streaming,omitempty"`
	// Models are the models PiG offers and the current model and thinking level; nil until the extension wrote them.
	Models *modelpicker.List `json:"models,omitempty"`
	// Context is the context window split by category, for the Context overlay; nil until the extension wrote it.
	Context *ctxwindow.Data `json:"context,omitempty"`
	// Tools is the /tools screen's data; nil until the extension wrote it.
	Tools []report.Tool `json:"tools,omitempty"`
	// Cost is the /cost screen's data; nil until the extension wrote it.
	Cost *report.Cost `json:"cost,omitempty"`
	// SystemPrompt is the /prompts screen's text.
	SystemPrompt string `json:"systemPrompt,omitempty"`
	// Prune is the pig-prune report; nil until that extension published one.
	Prune *prune.Data `json:"prune,omitempty"`
	// Agents is the pig-durable report; nil until that extension published one.
	Agents *agents.Data `json:"agents,omitempty"`
	// Commands are the slash commands extensions registered; nil until truffle-core wrote them.
	Commands []string `json:"commands,omitempty"`
	// SettingsTabs are the pages extensions add to /settings after the Truffle tab.
	SettingsTabs []settings.Page `json:"settingsTabs,omitempty"`
}

// Git is the repository state shown next to the branch.
type Git struct {
	State     string `json:"state,omitempty"`
	Behind    int    `json:"behind,omitempty"`
	Ahead     int    `json:"ahead,omitempty"`
	Stashes   int    `json:"stashes,omitempty"`
	Conflicts int    `json:"conflicts,omitempty"`
	Staged    int    `json:"staged,omitempty"`
	Unstaged  int    `json:"unstaged,omitempty"`
	Untracked int    `json:"untracked,omitempty"`
}

// Task is one entry of the to-do list; Status is pending, in_progress or completed.
type Task struct {
	Content    string `json:"content"`
	Status     string `json:"status"`
	ActiveForm string `json:"activeForm,omitempty"`
}

// OverrideEnv names a file that replaces the per-session path; it lets a fixture stand in for the extension.
const OverrideEnv = "TRUFFLE_LIVE_FILE"

// Path is the live file of a session, <agentDir>/truffle/live/<hash of the session file>.json; "" when either is
// unknown.
func Path(agentDir, sessionFile string) string {
	if agentDir == "" || sessionFile == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(sessionFile))

	return filepath.Join(agentDir, "truffle", "live", hex.EncodeToString(sum[:8])+".json")
}

// Reader parses a live file again only when its time or size changed. The zero value is ready.
type Reader struct {
	path    string
	modTime time.Time
	size    int64
	live    Live
	loaded  bool // a file was read since the path last had none
}

// Read returns the live state at path and whether it differs from the previous call's.
func (r *Reader) Read(path string) (Live, bool) {
	info, err := os.Stat(path)
	if path == "" || err != nil {
		had := r.loaded
		*r = Reader{path: path}

		return Live{}, had
	}

	if r.path == path && r.modTime.Equal(info.ModTime()) && r.size == info.Size() {
		return r.live, false
	}

	var live Live

	data, err := os.ReadFile(path) //nolint:gosec // the session's own live file or the fixture override
	if err == nil {
		_ = json.Unmarshal(data, &live) // malformed input keeps the zero value
	}

	*r = Reader{path: path, modTime: info.ModTime(), size: info.Size(), live: live, loaded: true}

	return live, true
}

// gitMarks is the status after the branch, starship-like: the operation in progress, then the counts that are not zero
// as ⇣ behind, ⇡ ahead, * stashes, ~ conflicts, + staged, ! unstaged and ? untracked.
func gitMarks(p style.Palette, g *Git) string {
	if g == nil {
		return ""
	}

	var parts []string

	if g.State != "" {
		parts = append(parts, p.Fg(style.Warning, g.State))
	}

	counts := []struct {
		glyph string
		n     int
		token style.Token
	}{
		{style.GitBehind, g.Behind, style.Info},
		{style.GitAhead, g.Ahead, style.Info},
		{"*", g.Stashes, style.TextMuted},
		{"~", g.Conflicts, style.Error},
		{"+", g.Staged, style.Success},
		{"!", g.Unstaged, style.Warning},
		{"?", g.Untracked, style.TextMuted},
	}

	for _, c := range counts {
		if c.n > 0 {
			parts = append(parts, p.Fg(c.token, c.glyph+strconv.Itoa(c.n)))
		}
	}

	return strings.Join(parts, " ")
}

// homeDir is the user's home directory, "" when unknown.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return home
}

// minRoom is the fewest cells a row's description or extra keeps; it is dropped below that.
const minRoom = 2

// row is one resource line: an icon, a title, then a description and extra text that give way before the title does.
type row struct {
	icon, title, desc, extra string
	hot                      bool // the pointer is over a clickable row
}

func (r row) render(p style.Palette, width int) string {
	used := 0
	if r.icon != "" {
		used = ansi.StringWidth(r.icon) + 1
	}

	extra := r.extra
	if extra != "" {
		if width-used-ansi.StringWidth(extra)-1 < minRoom {
			extra = ""
		} else {
			used += ansi.StringWidth(extra) + 1
		}
	}

	title := ansi.Truncate(r.title, max(0, width-used), style.Ellipsis)
	parts := []string{p.Fg(style.FgSubtle, title)}

	if r.hot {
		parts = []string{p.FgHover(style.FgBase, title)}
	}

	if r.desc != "" {
		if room := width - used - ansi.StringWidth(title) - 1; room >= minRoom {
			parts = append(parts, p.Fg(style.TextMuted, ansi.Truncate(r.desc, room, style.Ellipsis)))
		}
	}

	if extra != "" {
		parts = append(parts, extra)
	}

	if r.icon != "" {
		parts = append([]string{r.icon}, parts...)
	}

	return strings.Join(parts, " ")
}

// dash stands for the context figures while the window is unknown.
const dash = style.EmDash

// Streaming is the assistant message being written, as the extension reports it while it streams: the output the
// provider has counted so far, or a prediction when it has counted nothing yet.
type Streaming struct {
	// Out is the output tokens so far.
	Out int `json:"out"`
	// Guess marks Out as predicted from the characters streamed, not counted by the provider.
	Guess bool `json:"guess,omitempty"`
}

// Guessed reports whether the figures shown are a prediction, so they carry a "~".
func (g *Streaming) Guessed() bool { return g != nil && g.Guess }

// Apply adds the output of the message in flight to the footer's context use.
func (g *Streaming) Apply(f fe.Footer) fe.Footer {
	u := f.ContextUsage
	if g == nil || g.Out <= 0 || u.Unknown || u.ContextWindow <= 0 {
		return f
	}

	u.Tokens += g.Out
	u.Percent = float64(u.Tokens) * percentOf / float64(u.ContextWindow)
	f.ContextUsage = u

	return f
}

// marks is what precedes a figure by whether it is a prediction.
var marks = map[bool]string{true: "~"} //nolint:gochecknoglobals // the two marks

// estimate marks a figure that is a prediction.
func estimate(text string, guessed bool) string { return marks[guessed] + text }

// TodoRows draws the to-do list, for the To-Do overlay, with the status icons of the task's
// real state.
func TodoRows(p style.Palette, tasks []Task, width int) []string {
	rows := make([]string, 0, len(tasks))

	for _, task := range tasks {
		spec := style.Status(task.Status)
		r := row{icon: p.Fg(spec.Token, spec.Glyph), title: task.Content}

		if task.Status == "in_progress" && task.ActiveForm != "" {
			r.title = task.ActiveForm
		}

		rows = append(rows, r.render(p, width))
	}

	return rows
}
