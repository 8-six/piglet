package crushcheckpoints

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-checkpoints/internal/store"
)

// Help lines of the commands. They are silent: they restore files and show a toast and a compact block, and open
// nothing. The list of checkpoints is the Checkpoints overlay of the frontend.
const (
	undoDescription    = "Restore the files the last prompt changed (undo force skips the changed-since check)"
	redoDescription    = "Reapply the last undo (redo force skips the changed-since check)"
	restoreDescription = "Restore the files as they were before checkpoint N, undoing every newer prompt too"
	forceWord          = "force"
)

// terminal is what a restore needs from the host: the user, the workspace and the model.
type terminal interface {
	HasUI() bool
	Cwd() string
	Notify(message, level string)
	Confirm(title, message string) (any, error)
	SendMessage(customType, content string, display bool, opts sdk.SendMessageOptions) error
}

// restoration is what an undo, a redo or a restore changed, for the notice and the compact block.
type restoration struct {
	verb    string // Undid, Redid or Restored
	command string // the command the user ran
	turns   []store.Turn
	files   []string // the changed files, relative to the workspace
}

// run is an operation of the store: it returns the turns it restored.
type run func(force bool) ([]store.Turn, []store.Conflict, error)

func undoCommand(c *checkpoints) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		return c.restoreAndPublish(ctx, "Undid", "/"+UndoCommand, args, func(st *store.Store) run {
			return func(force bool) ([]store.Turn, []store.Conflict, error) { return one(st.Undo(force)) }
		})
	}
}

func redoCommand(c *checkpoints) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		return c.restoreAndPublish(ctx, "Redid", "/"+RedoCommand, args, func(st *store.Store) run {
			return func(force bool) ([]store.Turn, []store.Conflict, error) { return one(st.Redo(force)) }
		})
	}
}

func restoreCommand(c *checkpoints) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		id, rest, _ := strings.Cut(strings.TrimSpace(args), " ")

		n, err := strconv.Atoi(strings.TrimPrefix(id, "#"))
		if err != nil {
			return fmt.Errorf("restore needs a checkpoint number, got %q", id) //nolint:err113 // shown to the user
		}

		return c.restoreAndPublish(ctx, "Restored", "/"+RestoreCommand+" "+id, rest, func(st *store.Store) run {
			return func(force bool) ([]store.Turn, []store.Conflict, error) { return st.UndoTo(n, force) }
		})
	}
}

// restoreAndPublish runs [checkpoints.restore] and then publishes the report, whatever the outcome.
func (c *checkpoints) restoreAndPublish(
	ctx sdk.Context, verb, command, args string, op func(*store.Store) run,
) error {
	err := c.restore(ctx, verb, command, args, op)

	c.publish(ctx)

	return err
}

// one lifts the single-turn results of Undo and Redo to the shape of a [run].
func one(t store.Turn, conflicts []store.Conflict, err error) ([]store.Turn, []store.Conflict, error) {
	if err != nil {
		return nil, conflicts, err
	}

	return []store.Turn{t}, conflicts, err
}

// restore runs the operation. On a conflict it asks whether to go ahead when a user is present; "force" in args skips
// the check. The model is told on its next turn, since its context still shows its own edits.
func (c *checkpoints) restore(ctx terminal, verb, command, args string, op func(*store.Store) run) error {
	st := c.current()
	if st == nil {
		notice(ctx, "Checkpoints are off (see the Checkpoints page of /settings) or has no store.")

		return nil
	}

	do := op(st)

	turns, conflicts, err := do(strings.TrimSpace(args) == forceWord)
	if errors.Is(err, store.ErrConflict) && ctx.HasUI() {
		answer, _ := ctx.Confirm("Files changed since the agent edited them",
			listPaths(ctx.Cwd(), conflicts)+"\n\nRestore anyway, losing those changes?")

		if confirmed, ok := answer.(bool); !ok || !confirmed {
			c.reportRestored(ctx, verb, command, turns)

			return nil
		}

		var more []store.Turn

		more, _, err = do(true)
		turns = append(turns, more...)
	}

	if errors.Is(err, store.ErrNothingToUndo) || errors.Is(err, store.ErrNothingToRedo) {
		notice(ctx, err.Error()+".")

		return nil
	}

	c.reportRestored(ctx, verb, command, turns)

	if err != nil {
		return fmt.Errorf("%s: %w", strings.ToLower(verb), err)
	}

	return nil
}

func (c *checkpoints) reportRestored(ctx terminal, verb, command string, turns []store.Turn) {
	if len(turns) == 0 {
		return
	}

	res := restoration{verb: verb, command: command, turns: turns}

	for _, t := range turns {
		for _, f := range t.Files {
			res.files = append(res.files, relPath(ctx.Cwd(), f.Path))
		}
	}

	c.tell(ctx, res)
}

// tell shows the result as a toast and as a compact block, and tells the model on its next turn.
func (c *checkpoints) tell(ctx terminal, res restoration) {
	summary := res.summary()

	notice(ctx, summary)

	// A closed session cannot take the message.
	_ = ctx.SendMessage(MessageType, "The user ran "+res.command+": "+summary+
		". Read these files again before relying on their content.", true,
		sdk.SendMessageOptions{
			TriggerTurn: sdk.Bool(false),
			Details:     map[string]any{"verb": res.verb, "turns": res.labels(), "files": res.files},
		})
}

// summary is "Undid #3 “label”: a.go, b.go".
func (r restoration) summary() string {
	ids := make([]string, len(r.turns))
	for i, t := range r.turns {
		ids[i] = "#" + strconv.Itoa(t.ID)
	}

	label := ""
	if len(r.turns) == 1 {
		label = " “" + r.turns[0].Label + "”"
	}

	return r.verb + " " + strings.Join(ids, ", ") + label + ": " + strings.Join(r.files, ", ")
}

// labels are the "#id label" of each turn.
func (r restoration) labels() []string {
	out := make([]string, len(r.turns))
	for i, t := range r.turns {
		out[i] = "#" + strconv.Itoa(t.ID) + " " + t.Label
	}

	return out
}

// listPaths is the conflicting files, one per line, relative to cwd.
func listPaths(cwd string, conflicts []store.Conflict) string {
	paths := make([]string, len(conflicts))
	for i, c := range conflicts {
		paths[i] = relPath(cwd, c.Path)
	}

	return strings.Join(paths, "\n")
}

// notice shows msg as a toast when there is a UI.
func notice(ctx terminal, msg string) {
	if ctx.HasUI() {
		ctx.Notify(msg, "info")
	}
}
