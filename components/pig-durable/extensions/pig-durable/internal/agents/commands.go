package agents

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/subagent"
	"github.com/8-six/piglin/extensions/pig-durable/internal/worktree"
)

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

// backgroundCommand is /agent-bg, which piglin sends on ctrl+b while a subagent runs in the foreground.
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
	cleanDescription  = "Remove finished subagents' worktrees without uncommitted work: /agent-clean [id|all] [--force]"
	reloadDescription = "Read the settings and mode files again"
	cycleDescription  = "Switch to the next primary mode"

	backgroundDescription = "Move the running subagent to the background"
)

// cleanCommand removes the worktrees of finished runs: one by ID, or all. A worktree with uncommitted work is kept
// unless its ID is given with --force. Branches with commits are kept.
func cleanCommand(a *agents) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		a.touch(ctx)

		target, force, err := cleanArgs(args)
		if err != nil {
			ctx.Notify(err.Error(), "error")

			return nil
		}

		list, err := worktree.List(subagent.RunContext(ctx), ctx.Cwd())
		if err != nil {
			ctx.Notify(err.Error(), "error")

			return nil
		}

		removed, kept := a.cleanWorktrees(ctx, list, target, force)

		a.publish()
		ctx.Notify(fmt.Sprintf("Removed %d worktree(s). Branches with commits were kept.", removed), "info")

		if len(kept) > 0 {
			ctx.Notify("Kept, with uncommitted work: "+strings.Join(kept, ", ")+
				". Commit it, or discard it with /agent-clean <id> --force.", "warning")
		}

		return nil
	}
}

var errForceOne = errors.New("--force needs the ID of one subagent: /agent-clean <id> --force")

// cleanArgs reads "[id|all] [--force]".
func cleanArgs(args string) (target string, force bool, err error) {
	target = cleanAll

	for field := range strings.FieldsSeq(args) {
		if field == "--force" {
			force = true
		} else {
			target = field
		}
	}

	if force && target == cleanAll {
		return "", false, errForceOne
	}

	return target, force, nil
}

// cleanWorktrees removes the target worktrees and returns the IDs kept for their uncommitted work.
func (a *agents) cleanWorktrees(
	ctx sdk.Context, list []*worktree.Worktree, target string, force bool,
) (removed int, kept []string) {
	for _, wt := range list {
		if target != cleanAll && wt.ID != target || a.inUse(wt) {
			continue
		}

		dirty, err := a.removeWorktree(subagent.RunContext(ctx), wt, force)

		switch {
		case err != nil:
			ctx.Notify(err.Error(), "error")
		case dirty:
			kept = append(kept, wt.ID)
		default:
			removed++
		}
	}

	return removed, kept
}

// inUse reports a worktree of an unfinished run, here or in another process.
func (a *agents) inUse(wt *worktree.Worktree) bool {
	run, ok := a.registry.Get(wt.ID)

	return ok && !run.Snapshot().Status.Finished() || worktree.InUse(wt)
}

// removeWorktree removes wt. It is kept, and reported so, when it holds uncommitted work and discard is not given.
//
//nolint:revive // discard is the user's --force
func (a *agents) removeWorktree(ctx context.Context, wt *worktree.Worktree, discard bool) (kept bool, err error) {
	if !discard {
		dirty, err := worktree.Dirty(ctx, wt)
		if err != nil || dirty {
			return dirty, err
		}
	}

	return false, worktree.Remove(ctx, wt, true)
}
