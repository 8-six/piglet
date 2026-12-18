// Package pigtodo is the pig-todo extension of truffle, the to-do list: the todo tool, the pill above the editor,
// and the list the sidebar and the frontend's To-Do overlay show, published on an event truffle-core relays.
package pigtodo

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/8-six/truffle/extensions/pig-kit/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// app is the session's list. A handler may run while another reads it, so every access goes through [app.get] and
// [app.set].
type app struct {
	mu   sync.Mutex // guards list
	list list
	once sync.Once // subscribes to list requests once
}

// listen answers truffle-core's request for the list, which it sends once it listens: whichever extension starts
// first, the sidebar gets the list restored from the session.
func (a *app) listen(ctx sdk.Context) {
	a.once.Do(func() {
		_, _ = ctx.Events().On(request, func(ctx sdk.Context, _ any) error {
			_ = ctx.Events().Emit(channel, a.get()) // events are best effort; without the bus the panel stays empty

			return nil
		})
	})
}

func (a *app) get() list {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.list
}

func (a *app) set(l list) {
	a.mu.Lock()
	a.list = l
	a.mu.Unlock()
}

// show publishes the list for the sidebar and draws the pill above the editor while an item is open.
func (a *app) show(ctx sdk.Context) {
	l := a.get()

	_ = ctx.Events().Emit(channel, l) // events are best effort; without the bus the panel stays empty

	if !ctx.HasUI() {
		return
	}

	if !l.open() {
		_ = ctx.SetWidget(widgetKey, nil) // the widget is cosmetic

		return
	}

	// Lines, not SetWidgetRenderer: renderer rows are painted at the terminal's width, which truffle's dock never
	// has.
	lines := []string{" " + pill(painter(ctx), l, pillWidth(ctx))}
	_ = ctx.SetWidget(widgetKey, lines, sdk.WidgetOptions{"placement": "aboveEditor"}) // the widget is cosmetic
}

const (
	sidebarCells = 36 // the sidebar and the margins around the dock
	minPill      = 24
)

// pillWidth is the room the dock column leaves the pill.
func pillWidth(ctx sdk.Context) int {
	return max(ctx.Width()-sidebarCells, minPill)
}

// todoBody is the to-do list a todo call sent, completed first, then in progress, then pending, each with its glyph.
func todoBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	items, _ := args["todos"].([]any)

	type entry struct {
		rank int
		row  string
	}

	var entries []entry

	for _, raw := range items {
		fields, ok := raw.(map[string]any)
		if !ok {
			continue
		}

		label := value.As[string](fields["content"])

		switch value.As[string](fields["status"]) {
		case "completed":
			entries = append(entries, entry{0, mark(p, rowtext.TokenSuccess, rowtext.GlyphDone, label)})
		case "in_progress":
			if form := value.As[string](fields["activeForm"]); form != "" {
				label = form
			}

			entries = append(entries, entry{1, mark(p, rowtext.TokenAccent, rowtext.GlyphRunning, label)})
		default:
			entries = append(entries, entry{2, mark(p, rowtext.TokenMuted, rowtext.GlyphPending, label)})
		}
	}

	if len(entries) == 0 {
		return cards.Output(p, args, r)
	}

	slices.SortStableFunc(entries, func(a, b entry) int { return a.rank - b.rank })

	rows := make([]string, len(entries))
	for i, e := range entries {
		rows[i] = e.row
	}

	return rows
}

// mark is one to-do row: the glyph in its status colour, then the text.
func mark(p rowtext.Paint, token, glyph, text string) string {
	return p.Do(token, glyph) + " " + p.Do(rowtext.TokenText, text)
}

// onEvents registers the handlers that keep the list in step with the session.
func onEvents(e *sdk.Extension, a *app) {
	for _, event := range []string{sdk.EventSessionStart, sdk.EventSessionTree, sdk.EventSessionCompact} {
		e.OnEvent(event, func(ctx sdk.Context, _ map[string]any) (any, error) {
			a.listen(ctx)

			entries, err := ctx.SessionManager().GetBranch(nil)
			if err == nil {
				a.set(fromEntries(entries))
			}

			a.show(ctx)

			return nil, nil //nolint:nilnil // PiG's handler signature
		})
	}

	e.OnEvent(sdk.EventTurnEnd, func(ctx sdk.Context, _ map[string]any) (any, error) {
		_ = ctx.Events().Emit(channel, a.get()) // events are best effort; without the bus the panel stays empty

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("pig-todo")

	a := &app{}

	e.RegisterTool(tool(a))
	onEvents(e, a)
	e.ToolRenderer(cards.Renderer(map[string]cards.Body{toolName: todoBody}))

	return e
}

const (
	toolName  = "todo"
	widgetKey = "pig-todo"
	// channel carries the list to truffle-core, which writes it into the live file the sidebar reads.
	channel = "truffle:todos"
	// request asks for the list again; truffle-core sends it once it listens on channel.
	request = "truffle:todos:request"
)

// Statuses of an item.
const (
	pending    = "pending"
	inProgress = "in_progress"
	completed  = "completed"
)

// Theme tokens the pill and the screen paint with.
const (
	tokenText    = "text"
	tokenMuted   = "muted"
	tokenDim     = "dim"
	tokenAccent  = "accent"
	tokenSuccess = "success"
	tokenBorder  = "border"
)

// item is one entry of the list.
type item struct {
	Content string `json:"content"`
	Status  string `json:"status"`
	// ActiveForm is the text shown while the item is in progress, such as "Writing tests".
	ActiveForm string `json:"activeForm,omitempty"`
}

// list is the whole list, as the tool writes it, the event carries it and the session keeps it.
type list struct {
	Items []item `json:"todos"`
}

// errArguments marks a bad todo call; the message after it names the problem for the model.
var errArguments = errors.New("invalid arguments")

// parse reads the tool's arguments, {"todos": [{content, status, activeForm}]}, and names the first problem.
func parse(args map[string]any) (list, error) {
	raw, ok := args["todos"].([]any)
	if !ok {
		return list{}, fmt.Errorf("%w: todos must be a list of {content, status, activeForm}", errArguments)
	}

	l := list{Items: make([]item, 0, len(raw))}
	current := 0

	for i, r := range raw {
		it := itemOf(r)

		if strings.TrimSpace(it.Content) == "" {
			return list{}, fmt.Errorf("%w: todos[%d].content is empty", errArguments, i)
		}

		switch it.Status {
		case inProgress:
			current++
		case pending, completed:
		default:
			return list{}, fmt.Errorf("%w: todos[%d].status is %q; use pending, in_progress or completed",
				errArguments, i, it.Status)
		}

		l.Items = append(l.Items, it)
	}

	if current > 1 {
		return list{}, fmt.Errorf("%w: %d items are in_progress; keep exactly one in progress at a time",
			errArguments, current)
	}

	return l, nil
}

func itemOf(v any) item {
	fields := value.As[map[string]any](v)

	return item{
		Content: value.As[string](fields["content"]), Status: value.As[string](fields["status"]),
		ActiveForm: value.As[string](fields["activeForm"]),
	}
}

// fromEntries is the list the last todo on a session branch left, so it survives a reload, a tree move and a
// compaction.
func fromEntries(entries []map[string]any) list {
	for _, entry := range slices.Backward(entries) {
		msg := value.As[map[string]any](entry["message"])
		if msg["role"] != "toolResult" || msg["toolName"] != toolName || value.As[bool](msg["isError"]) {
			continue
		}

		raw, ok := value.As[map[string]any](msg["details"])["todos"]
		if !ok {
			continue
		}

		l := list{}
		for _, r := range value.As[[]any](raw) { // an emptied list is null
			l.Items = append(l.Items, itemOf(r))
		}

		return l
	}

	return list{}
}

// counts are how many items are done and how many there are.
func (l list) counts() (done, total int) {
	for _, it := range l.Items {
		if it.Status == completed {
			done++
		}
	}

	return done, len(l.Items)
}

// open reports whether an item is not completed.
func (l list) open() bool {
	done, total := l.counts()

	return done < total
}

// current is the item in progress.
func (l list) current() (item, bool) {
	for _, it := range l.Items {
		if it.Status == inProgress {
			return it, true
		}
	}

	return item{}, false
}

// label is what an item reads as: the active form while it is in progress.
func (it item) label() string {
	if it.Status == inProgress && it.ActiveForm != "" {
		return it.ActiveForm
	}

	return it.Content
}

func glyph(status string) string {
	switch status {
	case completed:
		return rowtext.GlyphDone
	case inProgress:
		return rowtext.GlyphRunning
	default:
		return rowtext.GlyphPending
	}
}

// summary is the text the model reads back after a call.
func (l list) summary() string {
	if len(l.Items) == 0 {
		return "To-do list cleared."
	}

	done, total := l.counts()
	lines := []string{fmt.Sprintf("To-do list updated (%d/%d done):", done, total)}

	for _, it := range l.Items {
		lines = append(lines, glyph(it.Status)+" "+it.Content)
	}

	return strings.Join(lines, "\n")
}

// Schema words used more than once.
const (
	typeString    = "string"
	keyType       = "type"
	keyDesc       = "description"
	guidelineList = "`todo`"
)

// tool is todo.
func tool(a *app) sdk.ToolDefinition {
	entry := map[string]any{
		keyType:    "object",
		"required": []any{"content", "status", "activeForm"},
		"properties": map[string]any{
			"content": map[string]any{
				keyType: typeString, "minLength": 1, keyDesc: `The item, imperative: "Run the tests"`,
			},
			"status": map[string]any{keyType: typeString, "enum": []any{pending, inProgress, completed}},
			"activeForm": map[string]any{
				keyType: typeString, "minLength": 1,
				keyDesc: `Present continuous, shown while in progress: "Running the tests"`,
			},
		},
	}

	return sdk.ToolDefinition{
		Name:  toolName,
		Label: "To-Do",
		Description: "Write the session's to-do list: pass the whole list each time, in order. Use it to plan and " +
			"track work with three or more steps, or a list of tasks the user gave. The user sees the list above " +
			"the prompt and in the sidebar.",
		PromptSnippet: "Write the to-do list that tracks multi-step work",
		PromptGuidelines: []string{
			"Use " + guidelineList + " for work with 3+ steps or when the user gives a list of tasks; skip it for single " +
				"trivial tasks and conversation.",
			guidelineList + " replaces the whole list: send every item each time, completed ones included, in their order.",
			"In " + guidelineList + ", mark an item in_progress before starting it and completed as soon as it is done; " +
				"keep exactly one in_progress.",
			"In " + guidelineList + ", never mark an item completed while tests fail or the work is partial; add an " +
				"item for the blocker instead.",
			guidelineList + " items: content is imperative (\"Run the tests\"), activeForm is present continuous " +
				"(\"Running the tests\") and shows while the item is in progress.",
		},
		Parameters: sdk.Schema{
			keyType:    "object",
			"required": []any{"todos"},
			"properties": map[string]any{
				"todos": map[string]any{keyType: "array", "items": entry, keyDesc: "The whole updated list"},
			},
		},
		ExecutionMode: "sequential",
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			l, err := parse(params)
			if err != nil {
				//nolint:nilerr // the model reads the problem in the result
				return sdk.ToolResult{Content: toolName + ": " + err.Error(), IsError: true}, nil
			}

			a.set(l)
			a.show(ctx)

			return sdk.ToolResult{Content: l.summary(), Details: l}, nil
		},
	}
}

// paint colours text with a theme token; the zero painter leaves it plain.
type paint func(token, text string) string

func (p paint) do(token, text string) string {
	if p == nil {
		return text
	}

	return p(token, text)
}

// painter colours with the active theme; without a UI, or after the session was replaced, text stays plain.
func painter(ctx sdk.Context) (p paint) {
	defer func() {
		if recover() != nil {
			p = nil
		}
	}()

	if !ctx.HasUI() {
		return nil
	}

	theme := ctx.UITheme()

	return func(token, text string) (out string) {
		defer func() {
			if recover() != nil { // an unknown token panics
				out = text
			}
		}()

		if text == "" {
			return text
		}

		return theme.Fg(token, text)
	}
}

const (
	minTask   = 8 // the pill drops the task when less room than this is left for it
	padCells  = 2 // a cell of padding on each side of the dialog's rows
	glyphCols = 2 // a glyph and the space after it
)

// pill is the one line above the editor: `To-Do 2/5 → writing tests`, the task cut to fit width.
func pill(p paint, l list, width int) string {
	done, total := l.counts()
	progress := fmt.Sprintf("%d/%d", done, total)
	line := p.do(tokenAccent, "To-Do") + " " + p.do(tokenMuted, progress)

	it, ok := l.current()
	if !ok {
		return line
	}

	room := width - len("To-Do ") - len(progress) - glyphCols - glyphCols
	if room < minTask {
		return line
	}

	return line + "  " + p.do(tokenAccent, rowtext.GlyphCurrent) + " " + p.do(tokenText, rowtext.Cut(it.label(), room))
}
