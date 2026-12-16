// Package crushgoal is the crush-goal extension of pig-crush: a persistent objective that the agent continues toward
// across turns until it completes it, pauses it, or exhausts its budget.
package crushgoal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// ctxHost binds the goal state machine to the PiG context of one handler call.
type ctxHost struct {
	ctx sdk.Context
	cfg settings
}

func (h ctxHost) settings() settings { return h.cfg }

func (h ctxHost) now() time.Time { return time.Now() }

func (h ctxHost) branch() ([]map[string]any, error) { return h.ctx.SessionManager().GetBranch(nil) }

func (h ctxHost) appendEntry(state State) error { return h.ctx.AppendEntry(EntryType, state) }

func (h ctxHost) sendUser(content, deliverAs string) error {
	return h.ctx.SendUserMessage(content, deliverAs)
}

func (h ctxHost) idle() bool {
	idle, err := h.ctx.IsIdle()

	return err == nil && idle
}

func (h ctxHost) publish(state State) {
	_ = h.ctx.Events().Emit(Channel, state) // events are best effort; without the bus the panel stays empty
}

func (h ctxHost) widget(state State) {
	if !h.ctx.HasUI() {
		return
	}

	if state.Status != statusActive {
		_ = h.ctx.SetWidget(WidgetKey, nil) // the widget is cosmetic

		return
	}

	// Lines, not SetWidgetRenderer: renderer rows are painted at the terminal's width, which pig-crush's dock never
	// has.
	lines := []string{" " + pill(cards.Painter(h.ctx), state)}
	_ = h.ctx.SetWidget(WidgetKey, lines, sdk.WidgetOptions{"placement": "aboveEditor"}) // the widget is cosmetic
}

func (h ctxHost) notify(message string) {
	if h.ctx.HasUI() {
		h.ctx.Notify(message, "warning")
	}
}

// pill is the one line above the editor: `Goal 1/20 turns · 1.2k/200k tokens`.
func pill(p rowtext.Paint, state State) string {
	turns := fmt.Sprintf("%d/%d turns", state.Turns, state.MaxTurns)
	tokens := rowtext.Count(state.Tokens) + "/" + rowtext.Count(state.MaxTokens) + " tokens"

	return p.Do(rowtext.TokenAccent, "Goal") + " " + p.Do(rowtext.TokenMuted, turns) + " " +
		p.Do(rowtext.TokenDim, rowtext.GlyphSeparator) + " " + p.Do(rowtext.TokenMuted, tokens)
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("crush-goal")
	a := &app{}

	e.RegisterTool(goalTool(a))
	e.ToolRenderer(cards.Renderer(map[string]cards.Body{ToolName: goalBody}))
	e.RegisterCommand(CommandName, sdk.CommandOptions{
		Description: "Start, view, edit, pause, resume or clear the session goal", Handler: a.command,
	})
	onEvents(e, a, announcer())

	return e
}

// onEvents registers the handlers that keep the goal in step with the session and the agent loop.
func onEvents(e *sdk.Extension, a *app, announce func(sdk.Context)) {
	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.listen(ctx)
		announce(ctx)
		a.restore(ctxHost{ctx: ctx})

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
	e.OnEvent(sdk.EventSessionTree, func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.restore(ctxHost{ctx: ctx})

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
	e.OnEvent(sdk.EventSessionCompact, func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.compact(ctxHost{ctx: ctx})

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
	e.OnEvent(sdk.EventAgentStart, func(_ sdk.Context, _ map[string]any) (any, error) {
		a.agentStart()

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
	e.OnEvent(sdk.EventAgentEnd, func(_ sdk.Context, data map[string]any) (any, error) {
		a.agentEnd(data)

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
	e.OnEvent(sdk.EventAgentSettled, func(ctx sdk.Context, data map[string]any) (any, error) {
		a.settled(ctxHost{ctx: ctx}, data)

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
	e.OnEvent(sdk.EventMessageEnd, func(ctx sdk.Context, data map[string]any) (any, error) {
		a.messageEnd(ctxHost{ctx: ctx}, data)

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
}

// listen subscribes to report requests once.
func (a *app) listen(ctx sdk.Context) {
	a.once.Do(func() {
		_, _ = ctx.Events().On(Request, func(ctx sdk.Context, _ any) error {
			a.show(ctxHost{ctx: ctx})

			return nil
		})
	})
}

// command serves /goal, reporting the goal status when no arguments are given.
func (a *app) command(ctx sdk.Context, args string) error {
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults

	cfg, cfgErr := loadSettings(dir)
	if cfgErr != nil && ctx.HasUI() {
		ctx.Notify("goal: "+cfgErr.Error(), "warning")
	}

	kind, text, err := parse(args, cfg.MaxText)
	if err != nil {
		notifyError(ctx, err)

		return err
	}

	if kind == commandOpen {
		return a.open(ctx)
	}

	err = a.apply(ctxHost{ctx: ctx, cfg: cfg}, kind, text)
	if err != nil {
		notifyError(ctx, err)
	}

	return err
}

// open reports the goal status as a notice instead of opening an overlay.
func (a *app) open(ctx sdk.Context) error {
	if ctx.HasUI() {
		ctx.Notify(summary(a.current()), "info")
	}

	return nil
}

// notifyError shows a command error as a toast.
func notifyError(ctx sdk.Context, err error) {
	if ctx.HasUI() {
		ctx.Notify(err.Error(), "error")
	}
}

// goalPath is the global goal settings file under agentDir.
func goalPath(agentDir string) string { return filepath.Join(agentDir, "pig-crush", "goal.json") }

// settings are the goal budgets read from goal.json.
type settings struct {
	MaxText   int `json:"maxText"`
	MaxTurns  int `json:"maxTurns"`
	MaxTokens int `json:"maxTokens"`
}

// defaultSettings are the budgets used when goal.json supplies none.
func defaultSettings() settings {
	return settings{MaxText: MaxText, MaxTurns: MaxTurns, MaxTokens: MaxTokens}
}

// settingsFile is goal.json as written: a key left out is nil and keeps the default.
type settingsFile struct {
	MaxText   *int `json:"maxText"`
	MaxTurns  *int `json:"maxTurns"`
	MaxTokens *int `json:"maxTokens"`
}

// loadSettings reads goal.json from the agent directory and clamps each value to its range. A missing file keeps the
// defaults; an unreadable or broken file reports the error with the defaults.
func loadSettings(agentDir string) (settings, error) {
	cfg := defaultSettings()
	if agentDir == "" {
		return cfg, nil
	}

	path := goalPath(agentDir)

	data, err := os.ReadFile(path) //nolint:gosec // the settings file
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}

	if err != nil {
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}

	var f settingsFile

	err = json.Unmarshal(data, &f)
	if err != nil {
		return cfg, fmt.Errorf("decode %s: %w", path, err)
	}

	cfg.MaxText = clamped(f.MaxText, cfg.MaxText, textMin, textMax)
	cfg.MaxTurns = clamped(f.MaxTurns, cfg.MaxTurns, turnsMin, turnsMax)
	cfg.MaxTokens = clamped(f.MaxTokens, cfg.MaxTokens, tokensMin, tokensMax)

	return cfg, nil
}

// clamped is v clamped to [lo, hi], or def when v is nil.
func clamped(v *int, def, lo, hi int) int {
	if v == nil {
		return def
	}

	return min(max(*v, lo), hi)
}

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field

const (
	typeInt   = "int"
	pageTitle = "Goal"
	tabOrder  = 65 // after the Agents page
	textMin   = 100
	textMax   = 20000
	turnsMin  = 1
	turnsMax  = 500
	tokensMin = 1000
	tokensMax = 10000000
)

// announcer announces the page when a session starts and whenever it is asked for (the crush extension may subscribe
// after this one started). Without pig-crush nobody listens.
func announcer() func(sdk.Context) {
	var pages settingspage.Announcer

	return func(ctx sdk.Context) {
		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
		if dir == "" {
			return
		}

		pages.Announce(ctx, settingsPage(goalPath(dir)))
	}
}

// settingsPage is the Goal page for the global file at path.
func settingsPage(file string) Tab {
	d := defaultSettings()

	return Tab{
		ID: "crush-goal", Title: pageTitle, Order: tabOrder, File: file,
		Note: "Saved to " + file + ". Applies to new or edited goals; a running or resumed goal keeps its stored limits.",
		Groups: []TabGroup{{Title: pageTitle, Fields: []TabField{
			{
				Key: "maxText", Label: "Objective length", Type: typeInt, Min: textMin, Max: textMax, Unit: "chars",
				Default: d.MaxText,
				Help:    "Most characters a new or edited goal objective may have.",
			},
			{
				Key: "maxTurns", Label: "Turn budget", Type: typeInt, Min: turnsMin, Max: turnsMax, Unit: "turns",
				Default: d.MaxTurns,
				Help:    "Continuation turns before a new or edited goal stops as budget-exhausted.",
			},
			{
				Key: "maxTokens", Label: "Token budget", Type: typeInt, Min: tokensMin, Max: tokensMax, Unit: "tokens",
				Default: d.MaxTokens, Help: "Assistant tokens before a new or edited goal stops as budget-exhausted.",
			},
		}}},
	}
}

// Schema words used more than once.
const (
	keyType    = "type"
	keyDesc    = "description"
	typeString = "string"
)

// goalTool is the goal tool the model calls to complete, block or inspect the goal.
func goalTool(a *app) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:  ToolName,
		Label: "Goal",
		Description: "Report or finish the session's goal: complete when the objective is fully achieved, blocked " +
			"with a reason when stuck, or status to read the current goal.",
		PromptSnippet: "Complete or report the active goal",
		PromptGuidelines: []string{
			"Call " + ToolName + " with action \"complete\" only when the objective is fully achieved and verified.",
			"Call " + ToolName + " with action \"blocked\" and a short reason when progress needs the user or is " +
				"impossible within current permissions; never change permissions to unblock it.",
			"Call " + ToolName + " with action \"status\" to read the objective, status and usage.",
		},
		Parameters: sdk.Schema{
			keyType:    "object",
			"required": []any{"action"},
			"properties": map[string]any{
				"action": map[string]any{
					keyType: typeString, "enum": []any{actionComplete, actionBlocked, actionStatus},
					keyDesc: "complete, blocked or status",
				},
				"reason": map[string]any{
					keyType: typeString, keyDesc: "Short reason for complete or blocked",
				},
			},
		},
		ExecutionMode: "sequential",
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			action := value.As[string](params["action"])
			reason := strings.TrimSpace(value.As[string](params["reason"]))

			text, err := a.toolAction(ctxHost{ctx: ctx}, action, reason)
			if err != nil {
				//nolint:nilerr // the model reads the problem in the result
				return sdk.ToolResult{Content: ToolName + ": " + err.Error(), IsError: true}, nil
			}

			return sdk.ToolResult{Content: text, Details: a.current()}, nil
		},
	}
}

// goalBody draws a goal tool card: the action, its reason and what happened.
func goalBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	action := value.As[string](args["action"])
	rows := []string{p.Do(rowtext.TokenAccent, ToolName) + " " + p.Do(rowtext.TokenText, action)}

	if reason := strings.TrimSpace(value.As[string](args["reason"])); reason != "" {
		rows = append(rows, p.Do(rowtext.TokenDim, reason))
	}

	if strings.TrimSpace(r.Text) != "" {
		for _, line := range cards.SplitRows(r.Text) {
			rows = append(rows, p.Do(rowtext.TokenDim, line))
		}
	}

	return rows
}
