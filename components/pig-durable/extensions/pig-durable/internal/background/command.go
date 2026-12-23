package background

import (
	"errors"
	"fmt"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/8-six/piglin/extensions/pig-kit/reportscreen"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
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
	errBGUsage      = errors.New("/bg takes list or stop <id>, or nothing to move the running command to the background")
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
				return showJobs(ctx, r)
			}

			ctx.Notify(text, "info")
			publishJobs(ctx, r)

			return nil
		case name == bgList && id == "":
			return showJobs(ctx, r)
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

// showJobs lists the running jobs. The piglin frontend knows the screen by its title and shows its own instead.
func showJobs(ctx sdk.Context, r *jobs.Registry) error {
	publishJobs(ctx, r)

	paint := cards.Painter(ctx)

	rows := jobRows(paint, r)
	if len(rows) == 0 || !ctx.HasUI() {
		ctx.Notify("No background jobs.", "info")

		return nil
	}

	rows = append(rows, "", paint.Do(rowtext.TokenMuted, "/bg stop <id> ends one."))

	return reportscreen.Open(ctx, "Background jobs", paint, rows)
}

// jobRows are the running background jobs, one a row.
func jobRows(p rowtext.Paint, r *jobs.Registry) []string {
	var rows []string

	jobsMu.Lock()

	for _, job := range r.List() {
		if s := job.Snapshot(); s.Running && s.Background {
			command := rowtext.Cut(firstLine(commands[job]), max(reportscreen.Width-len(job.ID)-len("  "), 1))
			rows = append(rows, p.Do(rowtext.TokenMuted, job.ID)+"  "+p.Do(rowtext.TokenText, command))
		}
	}
	jobsMu.Unlock()

	return rows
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
