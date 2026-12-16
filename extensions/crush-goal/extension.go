// Package crushgoal is the crush-goal extension of pig-crush: a persistent objective that the agent continues toward
// across turns until it completes it, pauses it, or exhausts its budget.
package crushgoal

import (
	"fmt"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"
)

// ctxHost binds the goal state machine to the PiG context of one handler call.
type ctxHost struct {
	ctx sdk.Context
}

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

// pill is the one line above the editor: `Goal 1/20 · 1.2K/200.0K`.
func pill(p rowtext.Paint, state State) string {
	turns := fmt.Sprintf("%d/%d", state.Turns, state.MaxTurns)
	tokens := rowtext.Count(state.Tokens) + "/" + rowtext.Count(state.MaxTokens)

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
	onEvents(e, a)

	return e
}

// onEvents registers the handlers that keep the goal in step with the session and the agent loop.
func onEvents(e *sdk.Extension, a *app) {
	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.listen(ctx)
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

// command serves /goal, opening the overlay marker when no arguments are given.
func (a *app) command(ctx sdk.Context, args string) error {
	kind, text, err := parse(args)
	if err != nil {
		notifyError(ctx, err)

		return err
	}

	if kind == commandOpen {
		return a.open(ctx)
	}

	err = a.apply(ctxHost{ctx: ctx}, kind, text)
	if err != nil {
		notifyError(ctx, err)
	}

	return err
}

// open shows the overlay marker for the frontend to replace with its Goal viewer, or reports the state without a UI.
func (a *app) open(ctx sdk.Context) error {
	if ctx.HasUI() && ctx.Mode() != "rpc" {
		err := openMarker(ctx)
		if err != nil {
			notifyError(ctx, err)
		}

		return err
	}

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

// The marker's width and title.
const overlayWidth = 60

// marker is the overlay the frontend replaces with its Goal viewer.
type marker struct{}

// Render draws the title row and the close marker the frontend looks for.
func (m *marker) Render(int) []string {
	return []string{ReportTitle, "", "esc close"}
}

// HandleInput closes on escape, enter or q.
func (m *marker) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	if tui.MatchesKey(data, tui.Key.Escape) || tui.MatchesKey(data, tui.Key.Enter) || data == "q" {
		return sdk.RemoteComponentResult{Done: true}, nil
	}

	return sdk.RemoteComponentResult{}, nil
}

// HandleMouse closes on a left click.
func (m *marker) HandleMouse(event sdk.MouseEvent) (sdk.RemoteComponentResult, error) {
	if event.Type == sdk.MouseClick && event.Button == sdk.MouseButtonLeft {
		return sdk.RemoteComponentResult{Done: true}, nil
	}

	return sdk.RemoteComponentResult{}, nil
}

// openMarker shows the overlay marker for the frontend to adopt.
func openMarker(ctx sdk.Context) error {
	_, err := ctx.Custom(&marker{}, sdk.RemoteOverlayOptions{
		Overlay:        true,
		OverlayOptions: &sdk.OverlayOptions{Width: sdk.OverlayCells(overlayWidth), Anchor: "center"},
	})
	if err != nil {
		return fmt.Errorf("show %s: %w", ReportTitle, err)
	}

	return nil
}
