// Package agents provides primary modes, subagents and permission rules for PiG sessions.
package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/8-six/truffle/extensions/pig-kit/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/cast"
	"github.com/8-six/truffle/extensions/pig-durable/internal/completion"
	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/mention"
	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/permission"
	"github.com/8-six/truffle/extensions/pig-durable/internal/primary"
	"github.com/8-six/truffle/extensions/pig-durable/internal/settings"
	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
	"github.com/8-six/truffle/extensions/pig-durable/internal/worktree"
)

// agents is the extension's state: settings, modes, the primary mode, subagent runs, skills and permission grants.
type agents struct {
	mu       sync.Mutex // guards settings, catalog, latest, loadErr, handoffs, skills, grants, permission cache and last
	settings settings.Settings
	catalog  *mode.Catalog
	latest   *sdk.Context // the main session's latest context; nil before the first event
	loadErr  error        // the last settings or mode file problem, reported once
	handoffs map[string]*subagent.Handoff
	skills   []mention.Skill
	grants   map[string]map[string]bool // the subjects the user allowed for the rest of a session, by session ID
	last     []byte                     // the last report published

	// perm, permErr and permStamp cache permissions.json until its modification time or size changes.
	perm      permission.Config
	permErr   error
	permStamp string

	gate     *journal.Gate
	primary  primary.Controller
	registry *subagent.Registry
	manager  *subagent.Manager
}

// newAgents loads the settings and modes for the working directory and builds the subagent machinery.
func newAgents() *agents {
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults

	a := &agents{
		registry: subagent.NewRegistry(subagent.HandoffDir(dir)), handoffs: map[string]*subagent.Handoff{},
	}

	cwd, _ := os.Getwd()
	a.load(cwd)

	a.manager = subagent.NewManager(a.registry, a.settingsNow, a.catalogNow, a.context)
	a.registry.OnChange = a.publish

	return a
}

// load reads the settings and mode files for cwd.
func (a *agents) load(cwd string) {
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults

	s, settingsErr := settings.Load(settings.Paths(dir, cwd)...)
	c, modesErr := mode.Load(mode.Dirs(dir, cwd)...)

	a.mu.Lock()
	defer a.mu.Unlock()

	a.settings, a.catalog = s, c
	a.loadErr = errors.Join(settingsErr, modesErr)
}

// takeLoadErr returns the last load problem and clears it, so it is reported once.
func (a *agents) takeLoadErr() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	err := a.loadErr
	a.loadErr = nil

	return err
}

func (a *agents) settingsNow() settings.Settings {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.settings
}

// baseConfig reads permissions.json again only when the file's modification time or size changed. fresh reports a
// reload, so a broken file is reported once per change.
func (a *agents) baseConfig() (cfg permission.Config, fresh bool, err error) {
	dir, _ := sdk.AgentDir()
	if dir == "" {
		return permission.Config{}, false, nil
	}

	path := permission.Path(dir)
	stamp := "missing"

	info, statErr := os.Stat(path)
	if statErr == nil {
		stamp = info.ModTime().String() + "/" + strconv.FormatInt(info.Size(), 10)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if stamp == a.permStamp {
		return a.perm, false, a.permErr
	}

	a.perm, a.permErr = permission.Load(path)
	a.permStamp = stamp

	return a.perm, true, a.permErr
}

func (a *agents) catalogNow() *mode.Catalog {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.catalog
}

// touch remembers the latest context of the main session, for work that outlives a handler.
func (a *agents) touch(ctx sdk.Context) {
	if a.childOf(ctx) != nil {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.latest = &ctx
}

// context is the main session's latest context, and false before there is one.
func (a *agents) context() (sdk.Context, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.latest == nil {
		return sdk.Context{}, false
	}

	return *a.latest, true
}

// childOf returns the handoff of the session ctx belongs to when it is a pig-agents subagent, else nil.
func (a *agents) childOf(ctx sdk.Context) *subagent.Handoff {
	id, err := ctx.GetSessionID()
	if err != nil || id == "" {
		return nil
	}

	if run, ok := a.registry.Child(id); ok {
		return &subagent.Handoff{RunID: run.ID, Mode: run.Mode, Depth: run.Depth, Policy: run.Policy}
	}

	a.mu.Lock()
	cached, known := a.handoffs[id]
	a.mu.Unlock()

	if known {
		return cached
	}

	h, ok, err := subagent.ReadHandoff(a.registry.HandoffDir, id)

	var found *subagent.Handoff

	switch {
	case err != nil:
		// An unreadable handoff must not open the child up: deny everything it tries.
		found = &subagent.Handoff{RunID: "unknown", Policy: denyAll()}
	case ok:
		found = &h
	default:
	}

	a.mu.Lock()
	a.handoffs[id] = found
	a.mu.Unlock()

	return found
}

// depth is 0 in the main session and the run's depth in a subagent.
func (a *agents) depth(ctx sdk.Context) int {
	child := a.childOf(ctx)
	if child != nil {
		return child.Depth
	}

	return 0
}

// cardResolver gives the run and status actions a result renderer: the run's progress while it works, then its
// report. Every other tool keeps what the remaining resolvers choose. The call header is the frontend's.
func cardResolver(name string, next func() *sdk.ToolRenderers) *sdk.ToolRenderers {
	if name != subagent.ToolAgent && name != subagent.ToolResult && name != subagent.ToolSteer &&
		name != subagent.ToolStop && name != "crush_agent" {
		return next()
	}

	return &sdk.ToolRenderers{
		Shell: sdk.ToolRenderShellSelf,
		Result: func(
			ctx sdk.Context, result sdk.ToolRenderResult, opts sdk.ToolRenderResultOptions,
			render sdk.ToolRenderContext, _ int,
		) ([]string, error) {
			text := resultText(result)
			if render.IsError {
				return strings.Split(strings.TrimRight(text, "\n"), "\n"), nil
			}

			if opts.IsPartial {
				return progressRows(painter(ctx), text), nil
			}

			if action, _ := render.Args["action"].(string); action == actionStatus && strings.HasPrefix(text, "- ") {
				rows := strings.Split(strings.TrimSpace(text), "\n")
				for i, row := range rows {
					rows[i] = listRow(row)
				}

				return rows, nil
			}

			if id, _ := render.Args["id"].(string); id != "" { // the header already shows the ID cut short
				text = strings.ReplaceAll(text, id, shortID(id))
			}

			return reportRows(painter(ctx), text), nil
		},
	}
}

const (
	actionStatus = "status"

	tokenDim    = "dim"
	tokenAccent = "accent"
	emptyText   = "No reply"
)

// progressRows is a streamed progress text: the state line in the accent colour, the running tool dim.
func progressRows(paint func(token, text string) string, text string) []string {
	rows := strings.Split(strings.TrimSpace(text), "\n")

	for i, row := range rows {
		if i == 0 {
			rows[i] = paint(tokenAccent, row)
		} else {
			rows[i] = paint(tokenDim, row)
		}
	}

	return rows
}

// reportRows is a finished run's text: the header line the report starts with dim, then the reply as the subagent
// wrote it. The framing the model reads around the reply stays out of the card.
func reportRows(paint func(token, text string) string, text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return []string{paint(tokenDim, emptyText)}
	}

	head, rest, found := strings.Cut(text, "\n\n")
	if !found || !strings.HasPrefix(head, "Subagent ") {
		return strings.Split(text, "\n")
	}

	_, framed, found := strings.Cut(rest, subagent.OutputOpen+"\n")
	if found {
		rest, _, _ = strings.Cut(framed, "\n"+subagent.OutputClose)
	}

	bodyRows := plainRows(strings.Split(rest, "\n"))
	rows := make([]string, 0, len(bodyRows)+len([]string{head, ""}))
	rows = append(rows, paint(tokenDim, headRow(head)), "")

	return append(rows, bodyRows...)
}

// headRow shortens a report's first line, "Subagent <id> (<mode>) done after 3s, 1 turn(s).", for the card.
func headRow(head string) string {
	words := strings.SplitN(head, " ", len([]string{"Subagent", "id", "rest"}))
	if len(words) < len([]string{"Subagent", "id", "rest"}) {
		return head
	}

	rest := strings.Replace(words[2], "1 turn(s).", "1 turn", 1)
	rest = strings.Replace(rest, " after 0s,", " after <1s,", 1)

	return words[0] + " " + shortID(words[1]) + " " + strings.Replace(rest, "turn(s).", "turns", 1)
}

func resultText(result sdk.ToolRenderResult) string {
	texts := make([]string, 0, len(result.Content))

	for _, block := range result.Content {
		if block["type"] == "text" {
			if text, ok := block["text"].(string); ok {
				texts = append(texts, text)
			}
		}
	}

	return strings.Join(texts, "\n")
}

// painter colours with the active theme; without a UI text stays plain.
func painter(ctx sdk.Context) func(token, text string) string {
	if !ctx.HasUI() {
		return func(_, text string) string { return text }
	}

	theme := ctx.UITheme()

	return func(token, text string) (out string) {
		defer func() {
			if recover() != nil { // an unknown token panics
				out = text
			}
		}()

		return theme.Fg(token, text)
	}
}

// switchCommand switches the primary mode by name; without a name it goes to the next one, like the shortcut.
func switchCommand(a *agents) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		a.touch(ctx)

		name := strings.TrimSpace(args)

		var err error
		if name == "" {
			err = a.cycle(ctx)
		} else {
			err = a.switchTo(ctx, name)
		}

		if err != nil {
			ctx.Notify(err.Error(), "warning")

			return nil
		}

		ctx.Notify("Mode: "+a.primary.CurrentName(), "info")

		return nil
	}
}

// cycleShortcut switches the main session to the next primary mode.
func cycleShortcut(a *agents) sdk.ShortcutFunc {
	return func(ctx sdk.Context) error {
		a.touch(ctx)

		err := a.cycle(ctx)
		if err != nil {
			ctx.Notify(err.Error(), "error")

			return nil
		}

		ctx.Notify("Mode: "+a.primary.CurrentName(), "info")

		return nil
	}
}

// backgroundShortcut moves the subagents the main session waits on to the background, as ctrl+b does in Claude Code.
func backgroundShortcut(a *agents) sdk.ShortcutFunc {
	return func(ctx sdk.Context) error {
		background(a, ctx)

		return nil
	}
}

// backgroundCommand is /agent-bg, the same move as the background key; Truffle sends it on ctrl+b while a subagent
// runs in the foreground, so the key keeps moving the cursor left the rest of the time.
func backgroundCommand(a *agents) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		background(a, ctx)

		return nil
	}
}

// background moves the foreground subagents to the background and says which, or that there were none.
func background(a *agents, ctx sdk.Context) {
	a.touch(ctx)

	moved := a.manager.Promote()
	if len(moved) == 0 {
		ctx.Notify("No subagent is running in the foreground.", "warning")

		return
	}

	ctx.Notify("Moved to the background: "+strings.Join(moved, ", "), "info")
}

// stopCommand stops a running subagent.
func stopCommand(a *agents) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		a.touch(ctx)

		id := strings.TrimSpace(args)
		if id == "" {
			ctx.Notify("usage: /"+StopCommand+" <id>", "warning")

			return nil
		}

		err := a.manager.Stop(id)
		if err != nil {
			ctx.Notify(err.Error(), "error")

			return nil
		}

		ctx.Notify("Stopping "+id, "info")

		return nil
	}
}

// reloadCommand reads the settings and mode files again.
func reloadCommand(a *agents) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		a.touch(ctx)
		a.load(ctx.Cwd())

		err := a.takeLoadErr()
		if err != nil {
			ctx.Notify(err.Error(), "warning")
		}

		a.publish()
		ctx.Notify(fmt.Sprintf("Reloaded %d modes. Tool parameters change after /reload.", len(a.catalogNow().All())), "info")

		return nil
	}
}

// Help lines of the commands.
const (
	cleanAll          = "all"
	switchDescription = "Switch the main session's mode: /agent <name>, /agent default, or /agent for the next one"
	stopDescription   = "Stop a running subagent: /agent-stop <id>"
	cleanDescription  = "Remove the worktrees of finished subagents: /agent-clean [id|all]; branches with commits are kept"
	reloadDescription = "Read the settings and mode files again"
	cycleDescription  = "Switch to the next primary mode"

	backgroundDescription = "Move the running subagent to the background"
)

// cleanCommand removes the worktrees of finished runs: one by ID, or all. Branches with commits are kept.
func cleanCommand(a *agents) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		a.touch(ctx)

		list, err := worktree.List(subagent.RunContext(ctx), ctx.Cwd())
		if err != nil {
			ctx.Notify(err.Error(), "error")

			return nil
		}

		target := strings.TrimSpace(args)
		if target == "" {
			target = cleanAll
		}

		removed := a.cleanWorktrees(ctx, list, target)

		a.publish()
		ctx.Notify(fmt.Sprintf("Removed %d worktree(s). Branches with commits were kept.", removed), "info")

		return nil
	}
}

func (a *agents) cleanWorktrees(ctx sdk.Context, list []*worktree.Worktree, target string) int {
	removed := 0

	for _, wt := range list {
		if target != cleanAll && wt.ID != target {
			continue
		}

		if run, ok := a.registry.Get(wt.ID); ok && !run.Snapshot().Status.Finished() {
			continue // still in use
		}

		err := worktree.Remove(subagent.RunContext(ctx), wt, true)
		if err != nil {
			ctx.Notify(err.Error(), "error")

			continue
		}

		removed++
	}

	return removed
}

func commandCompletion(a *agents, command string) sdk.ArgumentCompletionsFunc {
	return func(prefix string) ([]sdk.AutocompleteItem, error) {
		items, err := a.completionItems(command)
		if err != nil {
			return nil, err
		}

		result := make([]sdk.AutocompleteItem, 0, len(items))
		for _, item := range completion.Filter(prefix, items) {
			result = append(result, sdk.AutocompleteItem{Value: item.Value, Description: item.Description})
		}

		return result, nil
	}
}

func (a *agents) completionItems(command string) ([]completion.Item, error) {
	switch command {
	case SwitchCommand:
		modes := a.catalogNow().Primaries()
		items := make([]completion.Item, 0, len(modes)+1)

		items = append(items, completion.Item{Value: "default", Description: "Leave the current mode"})

		for _, m := range modes {
			if mode.Key(m.Name) != primary.Default {
				items = append(items, completion.Item{Value: m.Name, Description: m.Description})
			}
		}

		return items, nil
	case StopCommand:
		var items []completion.Item

		for _, run := range a.registry.Snapshots() {
			if !run.Status.Finished() {
				items = append(items, completion.Item{Value: run.ID, Description: run.Mode + ": " + run.Prompt})
			}
		}

		return items, nil
	case CleanCommand:
		return a.cleanCompletion()
	default:
		return nil, nil
	}
}

func (a *agents) cleanCompletion() ([]completion.Item, error) {
	items := []completion.Item{{Value: cleanAll, Description: "Remove all finished worktrees"}}

	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}

	trees, err := worktree.List(context.Background(), cwd)
	if err != nil {
		return nil, err
	}

	for _, tree := range trees {
		if run, ok := a.registry.Get(tree.ID); ok && !run.Snapshot().Status.Finished() {
			continue
		}

		items = append(items, completion.Item{Value: tree.ID, Description: tree.Branch})
	}

	return items, nil
}

// sessionStart reloads settings and modes for the session's directory, selects the primary mode (the --agent flag, else
// the defaultMode setting), announces the settings page and publishes the report.
func sessionStart(a *agents) sdk.EventFunc {
	var once sync.Once

	announce := announcer()

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		if a.childOf(ctx) != nil {
			return noResult()
		}

		a.touch(ctx)
		a.load(ctx.Cwd())

		err := a.takeLoadErr()
		if err != nil {
			ctx.Notify("pig-durable: "+err.Error(), "warning")
		}

		a.refreshSkills(ctx)

		if ctx.HasUI() {
			err := a.registerMentionCompletion(ctx)
			if err != nil {
				ctx.Notify("pig-durable: @ completion unavailable: "+err.Error(), "warning")
			}
		}

		a.startMode(ctx)
		announce(ctx)

		once.Do(func() {
			// Events are best effort; without the bus the panel stays empty.
			_, _ = ctx.Events().On(AgentsRequest, func(_ sdk.Context, _ any) error {
				a.forget()
				a.publish()

				return nil
			})
		})

		a.publish()

		return noResult()
	}
}

// startMode selects the mode the --agent flag names, else the defaultMode setting.
func (a *agents) startMode(ctx sdk.Context) {
	name := a.settingsNow().DefaultMode

	flag, err := ctx.GetFlag(AgentFlag)
	if err == nil {
		if s, ok := flag.(string); ok && s != "" {
			name = s
		}
	}

	if name == "" || name == primary.Default {
		return
	}

	err = a.switchTo(ctx, name)
	if err != nil {
		ctx.Notify("pig-durable: "+err.Error(), "warning")
	}
}

// beforeAgentStart adds the active mode's prompt to the main session's system prompt, and a hidden note about any
// subagent or subagent mode the user's prompt mentions with `@`.
func beforeAgentStart(a *agents) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		if a.childOf(ctx) != nil {
			return noResult()
		}

		a.touch(ctx)

		result := map[string]any{}

		base, _ := ctx.GetSystemPrompt()
		if prompt := a.primary.SystemPrompt(base); prompt != "" {
			result["systemPrompt"] = prompt
		}

		text := cast.As[string](data["prompt"])

		a.refreshSkills(ctx)

		note := mention.Note(text, a.registry.Snapshots(), a.catalogNow().Subagents(), time.Now())

		if skills := mention.SkillNote(text, a.skillsNow(), a.subagentNames()); skills != "" {
			if note != "" {
				note += "\n\n"
			}

			note += skills
		}

		if note != "" {
			result["message"] = map[string]any{"customType": MentionType, "content": note, "display": false}
		}

		if len(result) == 0 {
			return noResult()
		}

		return result, nil
	}
}

// toolCall enforces the permission rules.
func toolCall(a *agents) sdk.EventFunc { return a.checkToolCall }

// toolExecutionStart remembers the main session's latest context, for work that outlives a handler.
func toolExecutionStart(a *agents) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.touch(ctx)

		return noResult()
	}
}

// sessionShutdown disposes of every subagent when the main session ends; a child's shutdown leaves them.
func sessionShutdown(a *agents) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		if a.childOf(ctx) == nil {
			a.gate.Close()
			a.registry.DisposeAll()
		}

		return noResult()
	}
}

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}

// Register adds the agent modes, the agent tools and the permission gate to e. PiG gives every session its own
// instance, child sessions included. gate is closed before a shutdown ends the runs, so they stay recorded as running.
func Register(e *sdk.Extension, gate *journal.Gate) *Module {
	a := newAgents()
	a.gate = gate
	a.manager.Record = a.record

	e.Flag(AgentFlag, sdk.FlagOptions{Description: "Primary mode to start in (pig-agents)", Type: sdk.FlagString})
	e.RegisterTool(agentTool(a))
	e.ToolRenderer(cardResolver)
	e.MessageRenderer(subagent.MessageType, reportRenderer)
	e.RegisterCommand(SwitchCommand, sdk.CommandOptions{
		Description: switchDescription, Handler: switchCommand(a),
		GetArgumentCompletions: commandCompletion(a, SwitchCommand),
	})
	e.RegisterCommand(StopCommand, sdk.CommandOptions{
		Description: stopDescription, Handler: stopCommand(a),
		GetArgumentCompletions: commandCompletion(a, StopCommand),
	})
	e.RegisterCommand(CleanCommand, sdk.CommandOptions{
		Description: cleanDescription, Handler: cleanCommand(a),
		GetArgumentCompletions: commandCompletion(a, CleanCommand),
	})
	e.RegisterCommand(BackgroundCommand, sdk.CommandOptions{
		Description: backgroundDescription, Handler: backgroundCommand(a),
	})
	e.RegisterCommand(ReloadCommand, sdk.CommandOptions{
		Description: reloadDescription, Handler: reloadCommand(a),
		GetArgumentCompletions: commandCompletion(a, ReloadCommand),
	})

	if key := a.settingsNow().CycleKey; key != "" {
		e.Shortcut(key, cycleDescription, cycleShortcut(a))
	}

	if key := a.settingsNow().BackgroundKey; key != "" {
		e.Shortcut(key, backgroundDescription, backgroundShortcut(a))
	}

	e.OnEvent(sdk.EventSessionStart, sessionStart(a))
	e.OnEvent(sdk.EventBeforeAgentStart, beforeAgentStart(a))
	e.OnEvent(sdk.EventToolCall, toolCall(a))
	e.OnEvent(sdk.EventToolExecutionStart, toolExecutionStart(a))
	e.OnSessionShutdown(sessionShutdown(a))

	return &Module{agents: a}
}

// The glyphs this package draws, matching the frontend's style/glyphs.go: an extension cannot import the frontend, so
// it keeps its own copy of the tokens it uses.
const (
	glyphEllipsis = "…" // text cut short
)

// registerMentionCompletion offers `@<run id>` and `@<subagent mode>` in the editor, before whatever the chain offered
// for `@` (file paths).
func (a *agents) registerMentionCompletion(ctx sdk.Context) error {
	return ctx.AddAutocompleteProvider(
		func(_ sdk.Context, current *sdk.AutocompleteProvider) (*sdk.AutocompleteProvider, error) {
			return a.mentionProvider(current), nil
		},
	)
}

// mentionProvider wraps current, which may be nil, with the @ completions.
func (a *agents) mentionProvider(current *sdk.AutocompleteProvider) *sdk.AutocompleteProvider {
	triggers := []string{"@"}

	if current != nil {
		triggers = append(triggers, current.TriggerCharacters...)
	}

	return &sdk.AutocompleteProvider{
		TriggerCharacters: triggers,

		GetSuggestions: func(
			c sdk.Context, lines []string, line, col int, force bool,
		) (*sdk.AutocompleteSuggestions, error) {
			return a.mentionSuggestions(current, c, lines, line, col, force), nil
		},

		ApplyCompletion: func(
			c sdk.Context, lines []string, line, col int, item sdk.AutocompleteItem, prefix string,
		) (sdk.AutocompleteCompletion, error) {
			if a.isMentionCandidate(item.Value) && line >= 0 && line < len(lines) {
				return sdk.AutocompleteCompletion(mention.Apply(lines, line, col, item.Value, prefix)), nil
			}

			if current != nil && current.ApplyCompletion != nil {
				return current.ApplyCompletion(c, lines, line, col, item, prefix)
			}

			return sdk.AutocompleteCompletion(mention.Apply(lines, line, col, item.Value, prefix)), nil
		},

		ShouldTriggerFileCompletion: func(c sdk.Context, lines []string, line, col int) (bool, error) {
			if current != nil && current.ShouldTriggerFileCompletion != nil {
				return current.ShouldTriggerFileCompletion(c, lines, line, col)
			}

			return true, nil
		},
	}
}

// mentionSuggestions are our candidates for the word at the cursor, then current's when its prefix matches.
func (a *agents) mentionSuggestions(
	current *sdk.AutocompleteProvider, c sdk.Context, lines []string, line, col int, force bool,
) *sdk.AutocompleteSuggestions {
	var theirs *sdk.AutocompleteSuggestions

	if current != nil && current.GetSuggestions != nil {
		theirs, _ = current.GetSuggestions(c, lines, line, col, force)
	}

	if line < 0 || line >= len(lines) {
		return theirs
	}

	prefix, _, ok := mention.Prefix(lines[line], col)
	if !ok {
		return theirs
	}

	ours := mention.Filter(a.mentionCandidates(), prefix)
	if len(ours) == 0 {
		return theirs
	}

	items := make([]sdk.AutocompleteItem, 0, len(ours))

	for _, cand := range ours {
		items = append(items, sdk.AutocompleteItem{Value: cand.Value, Label: cand.Value, Description: cand.Description})
	}

	if theirs != nil && theirs.Prefix == prefix {
		items = append(items, theirs.Items...)
	}

	return &sdk.AutocompleteSuggestions{Items: items, Prefix: prefix}
}

// mentionCandidates are the @ completions: run IDs, subagent modes, then skills.
func (a *agents) mentionCandidates() []mention.Candidate {
	var out []mention.Candidate

	for _, r := range a.registry.Snapshots() {
		out = append(out, mention.Candidate{
			Value: "@" + r.ID, Description: fmt.Sprintf("subagent %s: %s", r.Status, r.Description),
		})
	}

	for _, m := range a.catalogNow().Subagents() {
		out = append(out, mention.Candidate{Value: "@" + m.Name, Description: "subagent mode: " + m.Description})
	}

	return append(out, mention.SkillCandidates(a.skillsNow(), out)...)
}

// subagentNames are the lower-case run IDs and subagent mode names, which win a clash with a skill name.
func (a *agents) subagentNames() map[string]bool {
	names := map[string]bool{}

	for _, r := range a.registry.Snapshots() {
		names[strings.ToLower(r.ID)] = true
	}

	for _, m := range a.catalogNow().Subagents() {
		names[strings.ToLower(m.Name)] = true
	}

	return names
}

// refreshSkills reads the session's skills from PiG; on failure the last list stays.
func (a *agents) refreshSkills(ctx sdk.Context) {
	opts, err := ctx.GetSystemPromptOptions()
	if err != nil {
		return
	}

	skills := make([]mention.Skill, 0, len(opts.Skills))

	for _, s := range opts.Skills {
		skills = append(skills, mention.Skill{Name: s.Name, Description: s.Description, Path: s.FilePath})
	}

	a.mu.Lock()
	a.skills = skills
	a.mu.Unlock()
}

// skillsNow is the last skill list read from PiG.
func (a *agents) skillsNow() []mention.Skill {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.skills
}

func (a *agents) isMentionCandidate(value string) bool {
	for _, c := range a.mentionCandidates() {
		if c.Value == value {
			return true
		}
	}

	return false
}

// switchTo selects a primary mode by name, or the session's own configuration for "default".
func (a *agents) switchTo(ctx sdk.Context, name string) error {
	if mode.Key(name) == primary.Default {
		a.primary.Reset(ctx)
		a.publish()

		return nil
	}

	m, ok := a.catalogNow().Get(name)
	if !ok || !m.Primary() {
		return fmt.Errorf("no primary mode %q; primary modes: %s", //nolint:err113 // shown to the user
			name, modeNames(a.catalogNow().Primaries()))
	}

	err := a.primary.Switch(ctx, m)
	a.publish()

	return err
}

// cycle switches to the primary mode after the current one.
func (a *agents) cycle(ctx sdk.Context) error {
	next := primary.Cycle(a.catalogNow().Primaries(), a.primary.CurrentName())

	return a.switchTo(ctx, next)
}

func modeNames(modes []mode.Mode) string {
	names := make([]string, len(modes))

	for i, m := range modes {
		names[i] = m.Name
	}

	return strings.Join(names, ", ")
}

// checkToolCall enforces permission rules: base permissions.json intersected with the active primary mode in the main
// session, and only the handoff policy in a child session.
func (a *agents) checkToolCall(ctx sdk.Context, data map[string]any) (any, error) {
	tool := cast.As[string](data["toolName"])
	input := cast.As[map[string]any](data["input"])

	child := a.childOf(ctx)
	if child != nil {
		return a.checkChild(child, tool, input), nil
	}

	a.touch(ctx)

	base, fresh, err := a.baseConfig()
	if err != nil && fresh && ctx.HasUI() {
		ctx.Notify("permissions: "+err.Error()+"; the base rules are ignored until the file is fixed", "warning")
	}

	var current *mode.Mode
	if m, ok := a.primary.Current(); ok {
		current = &m
	}

	decision := mainDecision(base, current, tool, input)

	switch decision.Action {
	case permission.Deny:
		return block(denyReason(tool, decision)), nil

	case permission.Ask:
		return a.askUser(ctx, tool, decision)

	case permission.Allow:
		return nil, nil //nolint:nilnil // a nil result lets the call through
	}

	return nil, nil //nolint:nilnil // a nil result lets the call through
}

// mainPolicy is the main session's effective policy: the base rules, tightened by the active mode's rules and tool
// list when there is one.
func mainPolicy(base permission.Config, m *mode.Mode) permission.Policy {
	policy := base.BasePolicy()
	if m != nil {
		return policy.Intersect(m.Permission).Intersect(m.ToolPolicy)
	}

	return policy
}

// mainDecision evaluates the main session's policy and applies yolo mode: a final ask becomes allow, while deny stays
// deny.
func mainDecision(
	base permission.Config, m *mode.Mode, tool string, input map[string]any,
) permission.Decision {
	d := mainPolicy(base, m).Evaluate(tool, input)
	if base.Enabled && base.Yolo && d.Action == permission.Ask {
		d.Action = permission.Allow
	}

	return d
}

// askUser puts an ask decision to the user; a nil result allows the call.
func (a *agents) askUser(ctx sdk.Context, tool string, decision permission.Decision) (any, error) {
	sessionID, _ := ctx.SessionManager().GetSessionID()
	grant := permission.Grant(tool, decision)

	if a.granted(sessionID, grant) {
		return nil, nil //nolint:nilnil // a nil result lets the call through
	}

	if !ctx.HasUI() {
		return block("The " + tool + " call needs approval and there is nobody to ask. Ask the user in chat."), nil
	}

	answer, ok, err := ctx.Select(permission.Title(tool, decision.Subject, ruleText(decision)), permission.Choices)
	if err != nil {
		return block("The approval dialog failed: " + err.Error()), nil //nolint:nilerr // fail closed
	}

	choice := cast.As[string](answer)

	switch {
	case ok && choice == permission.AllowOnce:
		return nil, nil //nolint:nilnil // a nil result lets the call through
	case ok && choice == permission.AllowSession:
		a.grant(sessionID, grant)

		return nil, nil //nolint:nilnil // a nil result lets the call through
	case ok && choice == permission.DenyReason:
		return a.denyWithReason(ctx, tool)
	default:
		return block("The user denied this " + tool + " call. Ask them how to proceed instead of retrying."), nil
	}
}

// denyWithReason asks why the call is denied and passes the reason to the model.
func (a *agents) denyWithReason(ctx sdk.Context, tool string) (any, error) {
	reason, given, _ := ctx.Input("Why deny this "+tool+" call?", "Tell the agent what to do instead")
	if text, ok := reason.(string); given && ok && strings.TrimSpace(text) != "" {
		return block("The user denied this " + tool + " call: " + strings.TrimSpace(text)), nil
	}

	return block("The user denied this " + tool + " call. Ask them how to proceed instead of retrying."), nil
}

// granted reports whether the user allowed grant for the rest of the session.
func (a *agents) granted(sessionID, grant string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return grant != "" && a.grants[sessionID][grant]
}

// grant remembers "Allow for this session" for the tool and subject behind grant.
func (a *agents) grant(sessionID, grant string) {
	if grant == "" {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.grants == nil {
		a.grants = map[string]map[string]bool{}
	}

	if a.grants[sessionID] == nil {
		a.grants[sessionID] = map[string]bool{}
	}

	a.grants[sessionID][grant] = true
}

// checkChild applies a subagent's handoff policy, ask counting as deny, and the depth limit on the agent tools; nil
// allows the call.
func (a *agents) checkChild(child *subagent.Handoff, tool string, input map[string]any) any {
	if slices.Contains(subagent.ToolNames, tool) && child.Depth > a.settingsNow().Subagents.MaxDepth {
		return block("Subagents cannot start or control subagents (pig-agents subagents.maxDepth).")
	}

	decision := child.Policy.Evaluate(tool, input)
	if decision.Action.Unattended() == permission.Deny {
		return block(unattendedDenyReason(tool, decision))
	}

	return nil
}

// block is a tool_call result that blocks the call with reason.
func block(reason string) map[string]any {
	return map[string]any{"block": true, "reason": reason}
}

func denyAll() permission.Policy {
	rule := permission.Rule{Tool: "*", Action: permission.Deny, Source: "unreadable handoff"}

	return permission.Policy{Rules: []permission.Rule{rule}}
}

// unattendedDenyReason tells the model why a child's call was blocked and not to work around it; ask becomes deny.
func unattendedDenyReason(tool string, d permission.Decision) string {
	if d.Action == permission.Ask {
		return fmt.Sprintf("Blocked: %s needs the user's approval (%s) and nobody can answer here. "+
			"Report that this step needs approval instead of working around it.", tool, ruleText(d))
	}

	return denyReason(tool, d)
}

// denyReason tells the model why a call was blocked: the rule's reason when it has one, else the rule text.
func denyReason(tool string, d permission.Decision) string {
	if d.Rule != nil && d.Rule.Reason != "" {
		return "Permission denied for " + tool + ": " + d.Rule.Reason
	}

	return "Permission denied for " + tool + " by rule " + ruleText(d) + ". Do not retry it."
}

// ruleText is the rule that decided d as "tool" or "tool pattern", "*" when none matched.
func ruleText(d permission.Decision) string {
	if d.Rule == nil {
		return "*"
	}

	if d.Rule.Pattern == "" {
		return d.Rule.Tool
	}

	return d.Rule.Tool + " " + d.Rule.Pattern
}

const (
	// MaxListed is the most runs the report lists; the live file stays small however long the session is.
	MaxListed = 50
	// ReportRunes is the longest run report kept in the live file.
	ReportRunes = 4000
	// PromptRunes is the longest task prompt kept in the live file.
	PromptRunes = 1000
)

// publish emits the report on the event bus when it changed since the last one.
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
		Mode: current, CycleKey: cfg.CycleKey, BackgroundKey: cfg.BackgroundKey, MaxConcurrent: cfg.Subagents.MaxConcurrent,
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

// Channels on the event bus. The truffle-core extension relays the report and the pages into the live file.
const (
	// AgentsChannel carries the current agents report.
	AgentsChannel = "truffle:agents"
	// AgentsRequest asks the extension to publish its report again.
	AgentsRequest = "truffle:agents:request" // asks for the report again
)

// Names of what pig-agents puts into PiG: the commands, the tools, the flag and the custom messages.
const (
	// SwitchCommand selects a primary mode.
	SwitchCommand = "agent"
	// StopCommand stops a subagent run.
	StopCommand = "agent-stop"
	// CleanCommand removes finished runs’ worktrees.
	CleanCommand = "agent-clean"
	// ReloadCommand reloads settings and modes.
	ReloadCommand = "agent-reload"
	// BackgroundCommand moves the subagents the main session waits on to the background.
	BackgroundCommand = "agent-bg"
	// AgentFlag selects the initial primary mode.
	AgentFlag = "agent"
	// MentionType identifies hidden mention messages.
	MentionType = "pig-agents-mention"
)

// DefaultMode is the mode name that leaves the primary modes and returns to the session's own configuration.
const DefaultMode = "default"

// Report is what the extension publishes on [AgentsChannel] and truffle-core writes as the live file's "agents"
// object (frontend/internal/agents reads it). Times are Unix milliseconds.
type Report struct {
	// Mode is the active primary mode, [DefaultMode] when the session runs on its own configuration.
	Mode string `json:"mode"`
	// CycleKey is the shortcut that switches to the next primary mode, empty when there is none.
	CycleKey string `json:"cycleKey"`
	// BackgroundKey is the shortcut that moves the subagents the main session waits on to the background.
	BackgroundKey string `json:"backgroundKey,omitempty"`
	// MaxConcurrent is how many runs go at once; more wait in the queue.
	MaxConcurrent int `json:"maxConcurrent"`
	// Modes are the agent definitions that are not disabled, by name.
	Modes []ModeInfo `json:"modes"`
	// Runs are the subagent runs, newest first, at most [MaxListed].
	Runs []RunInfo `json:"runs"`
}

// ModeInfo is one agent definition. Role is "primary", "subagent" or "all"; Source is its file or "built-in:<file>".
type ModeInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Role        string   `json:"role"`
	Model       string   `json:"model,omitempty"`
	Thinking    string   `json:"thinking,omitempty"`
	Tools       []string `json:"tools,omitempty"`
	Denied      []string `json:"denied,omitempty"`
	MaxTurns    int      `json:"maxTurns,omitempty"`
	Source      string   `json:"source"`
	Active      bool     `json:"active,omitempty"`
}

// RunInfo is one subagent run.
type RunInfo struct {
	ID          string `json:"id"`
	Mode        string `json:"mode"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Model       string `json:"model,omitempty"`
	Thinking    string `json:"thinking,omitempty"`
	Started     int64  `json:"started,omitempty"`
	Ended       int64  `json:"ended,omitempty"`
	Tool        string `json:"tool,omitempty"`
	Turns       int    `json:"turns"`
	MaxTurns    int    `json:"maxTurns,omitempty"`
	Tokens      int    `json:"tokens,omitempty"`
	Output      int    `json:"output,omitempty"`
	Background  bool   `json:"background,omitempty"`
	Branch      string `json:"branch,omitempty"`
	Worktree    string `json:"worktree,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	Error       string `json:"error,omitempty"`
	Report      string `json:"report,omitempty"`
}

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field

// announcer announces the permissions and agents pages when a session starts and whenever they are asked for (the
// truffle-core extension may subscribe after this one started). Without truffle nobody listens.
func announcer() func(sdk.Context) {
	var permissionPages, agentPages settingspage.Announcer

	return func(ctx sdk.Context) {
		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
		if dir == "" {
			return
		}

		permissionPages.Announce(ctx, permissionSettingsPage(permission.Path(dir)))

		page := settingsPage(settings.GlobalPath(dir))
		if cwd := ctx.Cwd(); cwd != "" {
			page.Project = settings.ProjectPath(cwd)
		}

		agentPages.Announce(ctx, page)
	}
}

const (
	typeBool, typeInt, typeString = "bool", "int", "string"
	pageTitle                     = "Agents"
	permissionsTitle              = "Permissions"
	settingsStep                  = 5
	maxConcurrentLimit            = 32
	maxDepthLimit                 = 8
	maxTurnsLimit                 = 500
	maxGraceTurnsLimit            = 20
	maxFinishedLimit              = 200
	permissionTabOrder            = 45 // after the Pruning page
	tabOrder                      = 60 // after truffle's own tabs and the Pruning page
)

// permissionSettingsPage is the Permissions page for permissions.json at file.
func permissionSettingsPage(file string) Tab {
	field := func(key, label, kind string, def any, help string) TabField {
		return TabField{Key: key, Label: label, Type: kind, Default: def, Help: help}
	}

	return Tab{
		ID: "pig-agents-permissions", Title: permissionsTitle, Order: permissionTabOrder, File: file,
		Note: "Saved to " + file + ". Rules go in its \"permission\" map, in pigpen's format: a tool, or a tool " +
			"with wildcard patterns over its command or path, set to allow, ask or deny; the last matching rule wins. " +
			"A convenience, not a sandbox: docs/ref/permissions.md lists what a rule cannot catch.",
		Groups: []TabGroup{{Title: permissionsTitle, Fields: []TabField{
			field("enabled", "Permission rules", typeBool, false, "Check each tool call against the rules."),
			field("yoloMode", "Yolo mode", typeBool, false, "Allow what the rules would ask about."),
			field("permission.*", "Default", typeString, "", "allow, ask or deny for a call no rule names; empty allows."),
		}}},
	}
}

// settingsPage is the page for the global file at file; a workspace .pi/pig-agents.json still wins for the keys it
// sets.
// modesGroup is the settings page's group of the start mode and the two keys.
func modesGroup(d settings.Settings) TabGroup {
	return TabGroup{Title: "Modes and keys", Fields: []TabField{
		{
			Key: "defaultMode", Label: "Start in mode", Type: typeString, Default: d.DefaultMode,
			Help: "The primary mode a session starts in; empty leaves the session as it is.",
		},
		{
			Key: "cycleKey", Label: "Cycle key", Type: typeString, Default: d.CycleKey,
			Help: "The shortcut that switches to the next primary mode; empty turns it off.",
		},
		{
			Key: "backgroundKey", Label: "Background key", Type: typeString, Default: d.BackgroundKey,
			Help: "A shortcut that moves the subagent you wait on to the background, as /agent-bg does; empty by default. " +
				"Truffle uses ctrl+b without it.",
		},
	}}
}

func settingsPage(file string) Tab {
	d := settings.Defaults()

	return Tab{
		ID: "pig-agents", Title: pageTitle, Order: tabOrder, File: file,
		Note: "Saved to " + file + ". Applies from the next session or /agent-reload. A workspace " +
			".pi/pig-agents.json wins for the keys it sets, marked project.",
		Groups: []TabGroup{
			modesGroup(d),
			{Title: "Subagents", Fields: []TabField{
				{
					Key: "subagents.maxConcurrent", Label: "Running at once", Type: typeInt, Min: 1, Max: maxConcurrentLimit,
					Unit: "jobs", Default: d.Subagents.MaxConcurrent, Help: "Runs that go at once; more wait in a queue.",
				},
				{
					Key: "subagents.maxDepth", Label: "Nesting depth", Type: typeInt, Max: maxDepthLimit, Unit: "levels",
					Default: d.Subagents.MaxDepth, Help: "Levels of subagents that may start their own; 0 means none.",
				},
				{
					Key: "subagents.defaultMaxTurns", Label: "Turn limit", Type: typeInt, Max: maxTurnsLimit, Step: settingsStep,
					Unit: "turns", Default: d.Subagents.DefaultMaxTurns,
					Help: "Turns a run may take when its mode sets no limit; 0 is unlimited.",
				},
				{
					Key: "subagents.graceTurns", Label: "Grace turns", Type: typeInt, Max: maxGraceTurnsLimit, Unit: "turns",
					Default: d.Subagents.GraceTurns,
					Help:    "Turns past the limit a run may take to wrap up before it is stopped.",
				},
				{
					Key: "subagents.background", Label: "Run in background", Type: typeBool, Default: d.BackgroundByDefault(),
					Help: "Start runs asynchronously unless the call says otherwise.",
				},
				{
					Key: "subagents.keepFinished", Label: "Finished runs kept", Type: typeInt, Max: maxFinishedLimit, Unit: "runs",
					Step:    settingsStep,
					Default: d.Subagents.KeepFinished, Help: "Finished runs that stay listed and resumable.",
				},
			}},
			{Title: "Worktrees", Fields: []TabField{
				{
					Key: "worktrees.enabled", Label: "Offer worktrees", Type: typeBool, Default: d.WorktreesEnabled(),
					Help: "Give the agent tool a worktree parameter (needs /reload).",
				},
				{
					Key: "worktrees.default", Label: "Worktree by default", Type: typeBool, Default: d.Worktrees.Default,
					Help: "Start a run in its own git worktree when neither the call nor the mode says.",
				},
			}},
		},
	}
}

// agentTool dispatches all agent actions through one tool.
func agentTool(a *agents) sdk.ToolDefinition {
	tool := spawnTool(a)
	tool.Description += "\nActions: run (default), status, steer, stop. Status accepts id and wait; " +
		"steer requires id and message; stop requires id."

	const runAction = "run"

	handlers := map[string]sdk.ToolDefinition{
		runAction: spawnTool(a), actionStatus: statusTool(a), "steer": steerTool(a), "stop": stopTool(a),
	}
	required := map[string][]string{runAction: {"prompt"}, "steer": {"id", "message"}, "stop": {"id"}}
	tool.Execute = func(ctx sdk.Context, params map[string]any) (any, error) {
		action := cast.As[string](params["action"])
		if action == "" {
			action = runAction
		}

		handler, ok := handlers[action]
		if !ok {
			//nolint:err113 // Validation error shown to the model.
			return nil, fmt.Errorf("unknown agent action %q; choose run, status, steer or stop", action)
		}

		keys := required[action]
		if action == actionStatus && cast.As[bool](params["wait"]) {
			keys = []string{"id"}
		}

		for _, key := range keys {
			if strings.TrimSpace(cast.As[string](params[key])) == "" {
				//nolint:err113 // Validation error shown to the model.
				return nil, fmt.Errorf("agent action %s requires %s", action, key)
			}
		}

		return handler.Execute(ctx, params)
	}

	return tool
}

// progressEvery is how often a foreground run streams its progress into the tool's block.
const progressEvery = time.Second

// spawnTool is the run action: start a subagent in one of the subagent modes, in front or in the background.
func spawnTool(a *agents) sdk.ToolDefinition {
	worktrees := a.settingsNow().WorktreesEnabled()

	return sdk.ToolDefinition{
		Name:        subagent.ToolAgent,
		Label:       "Agent",
		Description: subagent.AgentDescription(a.catalogNow().Subagents(), worktrees),
		Parameters:  subagent.AgentSchema(worktrees),
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			a.touch(ctx)

			if !a.settingsNow().WorktreesEnabled() {
				delete(params, "worktree")
			}

			req := subagent.ParseRequest(params)
			if child := a.childOf(ctx); child != nil {
				req.ParentPolicy = child.Policy
			} else {
				base, _, _ := a.baseConfig() // a broken file is reported by the tool_call gate

				var current *mode.Mode
				if m, ok := a.primary.Current(); ok {
					current = &m
				}

				req.ParentPolicy = mainPolicy(base, current)
			}

			run, err := a.manager.Start(ctx, req, a.depth(ctx))
			if err != nil {
				ctx.Notify(err.Error(), "error")

				return nil, fmt.Errorf("start subagent: %w", err)
			}

			snap := run.Snapshot()
			if snap.Background {
				return startedText(run.ID, run.Mode, snap), nil
			}

			if a.follow(ctx, run) {
				return movedText(run.ID, run.Mode), nil
			}

			return subagent.Report(run.Snapshot(), 0), nil
		},
	}
}

// startedText tells the model a background run began.
func startedText(id, modeName string, snap subagent.Snapshot) string {
	text := fmt.Sprintf("Started subagent %s (%s). Its report arrives as a message when it finishes; "+
		"continue with other work and do not poll.", id, modeName)

	if snap.Worktree != nil {
		text += fmt.Sprintf(" It works in %s on branch %s.", snap.Worktree.Path, snap.Worktree.Branch)
	}

	return text
}

// movedText tells the model the user moved a foreground run to the background.
func movedText(id, modeName string) string {
	return fmt.Sprintf("The user moved subagent %s (%s) to the background. Its report arrives as a message when it "+
		"finishes; continue with other work and do not poll.", id, modeName)
}

// follow waits for a foreground run, streaming its progress; a cancelled call stops the run. It reports whether the
// user moved the run to the background, so the call returns before the run ends.
func (a *agents) follow(ctx sdk.Context, run *subagent.Run) bool {
	ticker := time.NewTicker(progressEvery)
	defer ticker.Stop()

	for {
		select {
		case <-run.Wait():
			return false
		case <-run.Moved():
			return true
		case <-ctx.Done():
			_ = a.manager.Stop(run.ID) // the run may have ended already
			<-run.Wait()

			return false
		case <-ticker.C:
			_ = ctx.OnUpdate(subagent.Progress(run.Snapshot(), time.Now())) // progress updates are best effort
		}
	}
}

// statusTool is the status action: a subagent's status and report, or the list of this session's subagents.
func statusTool(a *agents) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:  subagent.ToolResult,
		Label: "Agent status",
		Description: "Get a subagent's status and report, also after it finished. Without id, list this session's " +
			"subagents. wait: true blocks until it finishes; use it only when you have nothing else to do.",
		Parameters: subagent.ResultSchema(),
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			id := cast.As[string](params["id"])
			if id == "" {
				return subagent.List(a.registry.Snapshots(), time.Now()), nil
			}

			run, ok := a.registry.Get(id)
			if !ok {
				return nil, fmt.Errorf("no subagent %q; call %s without id to list them", //nolint:err113 // shown to the model
					id, "agent action=status")
			}

			if cast.As[bool](params["wait"]) {
				select {
				case <-run.Wait():
				case <-ctx.Done():
					return nil, errCancelled
				}
			}

			snap := run.Snapshot()
			if !snap.Status.Finished() {
				return subagent.Progress(snap, time.Now()), nil
			}

			return subagent.Report(run.Fetch(), 0), nil
		},
	}
}

var errCancelled = errors.New("cancelled while waiting")

// steerTool is the steer action: send a message to a running subagent.
func steerTool(a *agents) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:        subagent.ToolSteer,
		Label:       "Agent steer",
		Description: "Send a message to a running subagent; it reads it at its next step.",
		Parameters:  subagent.SteerSchema(),
		Execute: func(_ sdk.Context, params map[string]any) (any, error) {
			id := cast.As[string](params["id"])
			message := cast.As[string](params["message"])

			err := a.manager.Steer(id, message)
			if err != nil {
				return nil, fmt.Errorf("steer %s: %w", id, err)
			}

			return "Sent to " + id + ".", nil
		},
	}
}

// stopTool is the stop action: stop a running subagent.
func stopTool(a *agents) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:        subagent.ToolStop,
		Label:       "Agent stop",
		Description: "Stop a running subagent.",
		Parameters:  subagent.StopSchema(),
		Execute: func(_ sdk.Context, params map[string]any) (any, error) {
			id := cast.As[string](params["id"])

			err := a.manager.Stop(id)
			if err != nil {
				return nil, fmt.Errorf("stop %s: %w", id, err)
			}

			return "Stopping " + id + ".", nil
		},
	}
}
