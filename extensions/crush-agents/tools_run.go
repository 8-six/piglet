package crushagents

import (
	"fmt"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

// progressEvery is how often a foreground run streams its progress into the tool's block.
const progressEvery = time.Second

// spawnTool is crush_agent: start a subagent in one of the subagent modes, in the foreground or the background. A
// foreground call streams the run's progress into its block while it waits. The worktree parameter exists only when
// worktrees are enabled in the settings read at load time.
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
				req.ParentPolicy = a.settingsNow().Permission
				if current, ok := a.primary.Current(); ok {
					req.ParentPolicy = req.ParentPolicy.Then(current.Permission).Intersect(current.ToolPolicy)
				}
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

			a.follow(ctx, run)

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

// follow waits for a foreground run, streaming its progress; a cancelled call stops the run.
func (a *agents) follow(ctx sdk.Context, run *subagent.Run) {
	ticker := time.NewTicker(progressEvery)
	defer ticker.Stop()

	for {
		select {
		case <-run.Wait():
			return
		case <-ctx.Done():
			_ = a.manager.Stop(run.ID) // the run may have ended already
			<-run.Wait()

			return
		case <-ticker.C:
			_ = ctx.OnUpdate(subagent.Progress(run.Snapshot(), time.Now())) // progress updates are best effort
		}
	}
}
