// Package crushtodo is the crush-todo extension of pig-crush: the todo_write tool, the pill above the editor, the list
// the sidebar shows (published on an event the crush extension relays) and /todos.
package crushtodo

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
)

const (
	toolName  = "todo_write"
	widgetKey = "crush-todo"
	// channel carries the list to the crush extension, which writes it into the live file the sidebar reads.
	channel = "pig-crush:todos"
)

// Statuses of an item.
const (
	pending    = "pending"
	inProgress = "in_progress"
	completed  = "completed"
)

// Crush's to-do glyphs.
const (
	glyphDone    = "✓"
	glyphPending = "•"
	glyphCurrent = "→"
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

// errArguments marks a bad todo_write call; the message after it names the problem for the model.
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
	fields := as[map[string]any](v)

	return item{
		Content:    as[string](fields["content"]),
		Status:     as[string](fields["status"]),
		ActiveForm: as[string](fields["activeForm"]),
	}
}

// as is v as a T, the zero value when it is not one.
func as[T any](v any) T {
	t, ok := v.(T)
	if !ok {
		var zero T

		return zero
	}

	return t
}

// fromEntries is the list the last todo_write on a session branch left, so it survives a reload, a tree move and a
// compaction. An entry is {"message": {"role": "toolResult", "toolName": ..., "details": {"todos": [...]}}}; results
// with other details, and errors, are skipped.
func fromEntries(entries []map[string]any) list {
	for _, entry := range slices.Backward(entries) {
		msg := as[map[string]any](entry["message"])
		if msg["role"] != "toolResult" || msg["toolName"] != toolName || as[bool](msg["isError"]) {
			continue
		}

		raw, ok := as[map[string]any](msg["details"])["todos"]
		if !ok {
			continue
		}

		l := list{}
		for _, r := range as[[]any](raw) { // an emptied list is null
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
		return glyphDone
	case inProgress:
		return glyphCurrent
	default:
		return glyphPending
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

// app is the session's list; a handler may run while another reads it.
type app struct {
	mu   sync.Mutex // guards list
	list list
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

	_ = ctx.Events().Emit(channel, l)

	if !ctx.HasUI() {
		return
	}

	if !l.open() {
		_ = ctx.SetWidget(widgetKey, nil)

		return
	}

	// Lines, not SetWidgetRenderer: renderer rows are painted at the terminal's width, which pig-crush's dock never has.
	lines := []string{" " + pill(painter(ctx), l, pillWidth(ctx))}
	_ = ctx.SetWidget(widgetKey, lines, sdk.WidgetOptions{"placement": "aboveEditor"})
}

const (
	sidebarCells = 36 // the sidebar and the margins around the dock
	minPill      = 24
)

// pillWidth is the room the dock column leaves the pill.
func pillWidth(ctx sdk.Context) int {
	return max(ctx.Width()-sidebarCells, minPill)
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("crush-todo")
	a := &app{}

	e.RegisterTool(tool(a))
	e.Command("todos", "Show the to-do list", todosCommand(a))

	// The branch holds the last list, so a start, a tree move or a compaction rebuilds it; every turn publishes it
	// again, since the crush extension may subscribe after the start.
	for _, event := range []string{sdk.EventSessionStart, sdk.EventSessionTree, sdk.EventSessionCompact} {
		e.OnEvent(event, func(ctx sdk.Context, _ map[string]any) (any, error) {
			entries, err := ctx.SessionManager().GetBranch(nil)
			if err == nil {
				a.set(fromEntries(entries))
			}

			a.show(ctx)

			return nil, nil //nolint:nilnil // PiG's handler signature
		})
	}

	e.OnEvent(sdk.EventTurnEnd, func(ctx sdk.Context, _ map[string]any) (any, error) {
		_ = ctx.Events().Emit(channel, a.get())

		return nil, nil //nolint:nilnil // PiG's handler signature
	})

	return e
}

// Schema words used more than once.
const (
	typeString    = "string"
	keyType       = "type"
	keyDesc       = "description"
	guidelineList = "`todo_write`"
)

// tool is todo_write. Its arguments follow the shape models are trained on: {"todos": [{content, status,
// activeForm}]}, the whole list each call.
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

const screenWidth = 50 // columns of the /todos dialog, border excluded

// todosCommand is /todos: the list in a dialog (esc, enter or q closes it), or a notice without a UI.
func todosCommand(a *app) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		l := a.get()

		if !ctx.HasUI() || ctx.Mode() == "rpc" {
			ctx.Notify(l.summary(), "info")

			return nil
		}

		_, err := ctx.Custom(&todosScreen{paint: painter(ctx), list: l}, sdk.RemoteOverlayOptions{
			Overlay:        true,
			OverlayOptions: &sdk.OverlayOptions{Width: sdk.OverlayCells(screenWidth), Anchor: "center"},
		})
		if err != nil {
			return fmt.Errorf("show the to-do list: %w", err)
		}

		return nil
	}
}

type todosScreen struct {
	paint paint
	list  list
}

// Render draws the dialog rows at width.
func (s *todosScreen) Render(width int) []string { return screen(s.paint, s.list, width) }

// HandleInput closes the dialog on esc, enter or q.
func (s *todosScreen) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	done := tui.MatchesKey(data, tui.Key.Escape) || tui.MatchesKey(data, tui.Key.Enter) || data == "q"

	return sdk.RemoteComponentResult{Done: done}, nil
}
