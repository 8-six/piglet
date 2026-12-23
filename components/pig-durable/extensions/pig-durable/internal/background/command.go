package background

import (
	"errors"
	"fmt"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
)

// Subcommands of /bg.
const (
	bgList = "list"
	bgStop = "stop"
)

var (
	errBGUsage      = errors.New("usage: /bg [list | stop <id>]")
	errNoRunningJob = errors.New("no running background job")
)

// bgCommand is /bg: without arguments it promotes the running foreground command, or lists the jobs when none runs.
func bgCommand(r *jobs.Registry) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		name, id := subcommand.Split(args)

		switch {
		case name == "":
			text, level := promote(r)
			if level != promoted {
				text = jobList(r)
			}

			ctx.Notify(text, "info")
			publishJobs(ctx, r)

			return nil
		case name == bgList && id == "":
			ctx.Notify(jobList(r), "info")

			return nil
		case name == bgStop && id != "":
			return stopJob(r, id)
		default:
			return errBGUsage
		}
	}
}

func stopJob(r *jobs.Registry, id string) error {
	job, ok := r.Get(id)
	if !ok || !job.Snapshot().Running {
		return fmt.Errorf("%w %q", errNoRunningJob, id)
	}

	job.Stop(stopGrace)

	return nil
}

// bgSubcommands are what /bg completes.
func bgSubcommands(r *jobs.Registry) []subcommand.Command {
	return []subcommand.Command{
		{Name: bgList, Description: "List the background jobs"},
		{Name: bgStop, Description: "Stop a background job", Args: func() ([]subcommand.Item, error) {
			var items []subcommand.Item

			for _, job := range r.List() {
				if job.Snapshot().Running {
					items = append(items, subcommand.Item{Value: job.ID, Description: firstLine(commandOf(job))})
				}
			}

			return items, nil
		}},
	}
}

// promoted is the notice level of a promotion that found a command.
const promoted = "info"

// promote moves the running foreground command to the background.
func promote(r *jobs.Registry) (text, level string) {
	for _, job := range r.List() {
		if job.Promote() {
			return "Moved to the background: " + firstLine(commandOf(job)), promoted
		}
	}

	return "No foreground bash command is running.", "warning"
}

// jobList is the running background jobs, one a line.
func jobList(r *jobs.Registry) string {
	var lines []string

	jobsMu.Lock()

	for _, job := range r.List() {
		if s := job.Snapshot(); s.Running && s.Background {
			lines = append(lines, job.ID+"  "+firstLine(commands[job]))
		}
	}
	jobsMu.Unlock()

	if len(lines) == 0 {
		return "No background jobs."
	}

	return "Background jobs, /bg stop <id> ends one:\n" + strings.Join(lines, "\n")
}

// notifyPromotion promotes and tells the user what happened.
func notifyPromotion(ctx sdk.Context, r *jobs.Registry) {
	text, level := promote(r)
	ctx.Notify(text, level)
	publishJobs(ctx, r)
}

// promoteShortcut is the key that does what /bg does without arguments.
func promoteShortcut(r *jobs.Registry) sdk.ShortcutFunc {
	return func(ctx sdk.Context) error {
		notifyPromotion(ctx, r)

		return nil
	}
}
