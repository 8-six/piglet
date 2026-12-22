package agents

import (
	"fmt"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
	"github.com/8-six/truffle/extensions/pig-durable/internal/worktree"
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
