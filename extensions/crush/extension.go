// Package crush is the crush extension of pig-crush: tool card bodies, the live state file the frontend's sidebar
// reads, /sessions and the /context, /tools, /cost and /prompts screens.
package crush

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
)

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("crush")
	live := &state{}

	e.ToolRenderer(resolveRenderer)

	e.Command("sessions", "Switch to another session of this workspace", sessionsCommand)
	e.Command("context", "What fills the context window: breakdown, plan usage, session tokens and cost",
		screenCommand(live, "Context", contextRows))
	e.Command("tools", "Every tool by source, with declaration size and calls", screenCommand(live, "Tools", toolRows))
	e.Command("cost", "Session tokens and cost by kind", screenCommand(live, "Cost", costRows))

	e.Command("crush-context-refresh", "Rewrite the live file's context breakdown (sent by the Context overlay)",
		refreshCommand(live))
	e.Command("crush-model", "Switch model to provider/id (sent by the sidebar's model overlay)", modelCommand)
	e.Command("crush-thinking", "Set the thinking level (sent by the sidebar's model overlay)", thinkingCommand)

	for key, shortcut := range overlayShortcuts {
		e.ShortcutWithOptions(key, sdk.ShortcutOptions{Description: shortcut.description, Global: true},
			func(ctx sdk.Context) error { return shortcut.run(ctx, "") })
	}

	e.Command("prompts", "The system prompt", promptsCommand(live))

	e.OnSessionStart(sessionStart(live))

	e.OnEvent(sdk.EventMessageStart, func(_ sdk.Context, data map[string]any) (any, error) {
		live.messageStarted(data)

		return noResult()
	})

	for _, event := range []string{
		sdk.EventModelSelect, sdk.EventThinkingLevelSelect, sdk.EventTurnEnd, sdk.EventMessageEnd, sdk.EventAgentEnd,
		sdk.EventToolResult, sdk.EventSessionCompact,
	} {
		e.OnEvent(event, func(ctx sdk.Context, data map[string]any) (any, error) {
			if event == sdk.EventMessageEnd {
				live.messageEnded(data)
			}

			if event == sdk.EventTurnEnd || event == sdk.EventToolResult {
				live.refreshGit()
			}

			if event != sdk.EventToolResult {
				live.write(ctx)
			}

			return noResult()
		})
	}

	e.OnSessionShutdown(func(sdk.Context, map[string]any) (any, error) {
		live.remove()

		return noResult()
	})

	return e
}

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}

// sessionsCommand lists the workspace's sessions, newest first, and switches to the one picked.
func sessionsCommand(ctx sdk.Context, _ string) error {
	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	current := ""

	file, err := ctx.GetSessionFile()
	if err == nil && file != nil {
		current = *file
	}

	labels, paths := sessionChoices(infos, current, time.Now())

	if !ctx.HasUI() {
		ctx.Notify("Sessions:\n"+strings.Join(labels, "\n"), "info")

		return nil
	}

	picked, ok, err := ctx.Select("Sessions", labels)
	if err != nil {
		return fmt.Errorf("pick a session: %w", err)
	}

	path := paths[str(picked)]
	if !ok || path == "" || path == current {
		return nil
	}

	_, err = ctx.SwitchSession(path, nil)
	if err != nil {
		return fmt.Errorf("switch to %s: %w", path, err)
	}

	return nil
}

// sessionChoices are the picker's labels, newest session first, and the session file of each label. A label is the
// title and the age; two sessions that would read alike get a number.
func sessionChoices(infos []sdk.SessionInfo, current string, now time.Time) (labels []string, paths map[string]string) {
	sorted := slices.Clone(infos)
	slices.SortStableFunc(sorted, func(a, b sdk.SessionInfo) int { return b.Modified.Compare(a.Modified) })

	paths = map[string]string{}

	for _, info := range sorted {
		name := ""
		if info.Name != nil {
			name = *info.Name
		}

		mark := "  "
		if info.Path == current {
			mark = "● "
		}

		label := mark + sessionTitle(name, info.FirstMessage) + "  " + age(now, info.Modified)
		for n := 2; paths[label] != ""; n++ {
			label = fmt.Sprintf("%s (%d)", label, n)
		}

		labels = append(labels, label)
		paths[label] = info.Path
	}

	return labels, paths
}

// sessionTitle is the session's name, else the first line of its first message.
func sessionTitle(name, first string) string {
	title := strings.TrimSpace(name)
	if title == "" {
		title, _, _ = strings.Cut(strings.TrimSpace(first), "\n")
	}

	return cmp.Or(title, "(empty session)")
}

// age is how long ago t was, in Crush's short form: "now", "5m", "3h", "2d", "4w".
func age(now, t time.Time) string {
	d := now.Sub(t)

	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < hoursInDay*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 2*hoursInWeek*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/hoursInDay))
	default:
		return fmt.Sprintf("%dw", int(d.Hours()/hoursInWeek))
	}
}

// gather reads the report's data from PiG.
func gather(ctx sdk.Context, live *state) report {
	r := report{
		Model: ctx.Model(), Provider: ctx.ModelProvider(), Prompt: readPrompt(ctx),
		Calls: map[string]int{}, Now: time.Now(),
	}

	r.Thinking, _ = ctx.GetThinkingLevel()

	r.Window, r.Used, r.Known = contextUsage(ctx)

	info, err := ctx.GetModelInfo()
	if err == nil && info != nil {
		r.Rates = rates{info.InputCostPer1M, info.OutputCostPer1M, info.CacheReadCostPer1M, info.CacheWriteCostPer1M}
	}

	branch, err := ctx.GetBranch()
	if err == nil {
		r.Totals, r.Calls = branchTotals(branch)
	}

	live.mu.Lock()
	r.Usage = live.usage
	live.mu.Unlock()

	return r
}

// refreshCommand rewrites the live file, whose context breakdown the Context overlay reads.
func refreshCommand(live *state) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		live.write(ctx)

		return nil
	}
}

// contextUsage is the model's window and PiG's token count in it; known is false while PiG lacks the count.
func contextUsage(ctx sdk.Context) (window, used int, known bool) {
	usage, err := ctx.GetContextUsage()
	if err != nil || usage == nil {
		return 0, 0, false
	}

	if usage.Tokens == nil {
		return usage.ContextWindow, 0, false
	}

	return usage.ContextWindow, *usage.Tokens, true
}

// branchTotals sums the assistant messages' tokens and counts the tool calls by tool.
func branchTotals(branch []sdk.BranchEntry) (totals, map[string]int) {
	var t totals

	calls := map[string]int{}

	for _, entry := range branch {
		for _, call := range entry.ToolCalls {
			calls[call.Name]++
		}

		if entry.Role != roleAssistant || entry.Usage == nil {
			continue
		}

		t.Input += entry.Usage.Input
		t.Output += entry.Usage.Output
		t.CacheRead += entry.Usage.CacheRead
		t.CacheWrite += entry.Usage.CacheWrite
		t.Messages++
	}

	return t, calls
}

// screenCommand opens one screen of the report, or prints it as notices without a UI.
func screenCommand(live *state, title string, rows func(paint, report, int) []string) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		r := gather(ctx, live)
		p := painter(ctx)

		return show(ctx, title, func(width int) []string { return rows(p, r, width) })
	}
}

func promptsCommand(live *state) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		text := gather(ctx, live).Prompt.text
		p := painter(ctx)

		return show(ctx, "Prompts", func(width int) []string { return promptRows(p, text, width) })
	}
}

const (
	screenWidth = 66  // a report screen's width, border excluded
	notifyWidth = 100 // the width reports are drawn at when there is no dialog
	frameRows   = 6   // rows of a report screen besides its body: title, hints, spacing, border
	heightNumer = 4   // a screen takes heightNumer/heightDenom of the terminal's height
	heightDenom = 5
	borderCells = 2
)

func show(ctx sdk.Context, title string, rows func(width int) []string) error {
	if !ctx.HasUI() || ctx.Mode() == "rpc" {
		ctx.Notify(title+"\n"+strings.Join(rows(notifyWidth), "\n"), "info")

		return nil
	}

	height := max(ctx.Height()*heightNumer/heightDenom-frameRows, frameRows)
	pager := &pager{title: title, height: height, body: rows, p: painter(ctx)}

	_, err := ctx.Custom(pager, sdk.RemoteOverlayOptions{
		Overlay:        true,
		OverlayOptions: &sdk.OverlayOptions{Width: sdk.OverlayCells(screenWidth + borderCells), Anchor: "center"},
	})
	if err != nil {
		return fmt.Errorf("show %s: %w", title, err)
	}

	return nil
}

// pager is a scrolling report screen: a title, height body rows at a time, a hint line. The frontend draws the frame.
type pager struct {
	title  string
	height int
	body   func(width int) []string
	p      paint
	top    int // first body row shown
}

// Render draws the rows from the scroll position.
func (g *pager) Render(width int) []string {
	body := g.body(max(width, 1))
	hints := "esc close"

	if len(body) > g.height {
		g.top = min(max(g.top, 0), len(body)-g.height)
		body = body[g.top : g.top+g.height]
		hints = "↑↓ scroll • pgup/pgdn page • esc close"
	}

	rows := append([]string{g.p.do(tokenAccent, g.title), ""}, body...)

	return append(rows, "", g.p.do(tokenDim, hints))
}

// HandleInput scrolls, or closes on escape, enter or q.
func (g *pager) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	switch {
	case strings.HasPrefix(data, "\x1b[<"):
	case tui.MatchesKey(data, tui.Key.Up), data == "k":
		g.top--
	case tui.MatchesKey(data, tui.Key.Down), data == "j":
		g.top++
	case tui.MatchesKey(data, tui.Key.PageUp):
		g.top -= g.height
	case tui.MatchesKey(data, tui.Key.PageDown), data == " ":
		g.top += g.height
	case tui.MatchesKey(data, tui.Key.Home), data == "g":
		g.top = 0
	case tui.MatchesKey(data, tui.Key.End), data == "G":
		g.top = math.MaxInt32
	case tui.MatchesKey(data, tui.Key.Escape), tui.MatchesKey(data, tui.Key.Enter), data == "q":
		return sdk.RemoteComponentResult{Done: true}, nil
	default:
	}

	g.top = max(g.top, 0)

	return sdk.RemoteComponentResult{}, nil
}

// sessionStart starts the live state and puts the skills in the `@` list.
func sessionStart(live *state) func(sdk.Context, map[string]any) (any, error) {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		err := addSkillCompletion(ctx)
		if err != nil {
			ctx.Notify(fmt.Sprintf("pig-crush: skill completion: %v", err), "warning")
		}

		live.listen(ctx)
		live.watchGit(ctx.Cwd())
		live.write(ctx)

		return noResult()
	}
}
