package background

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
)

var (
	errBGUsage      = errors.New("usage: /bg stop <id>")
	errNoRunningJob = errors.New("no running background job")
)

// bgCommand is /bg: without arguments it promotes the running foreground command, or lists the jobs when none runs, and
// "stop <id>" ends a running job.
func bgCommand(r *jobs.Registry) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		fields := strings.Fields(args)
		if len(fields) == 0 {
			text, level := promote(r)
			if level != promoted {
				text = jobList(r)
			}

			ctx.Notify(text, "info")
			publishJobs(ctx, r)

			return nil
		}

		if len(fields) != 2 || fields[0] != "stop" {
			return errBGUsage
		}

		job, ok := r.Get(fields[1])
		if !ok || !job.Snapshot().Running {
			return fmt.Errorf("%w %q", errNoRunningJob, fields[1])
		}

		job.Stop(stopGrace)

		return nil
	}
}

// bgCompletions offers "stop" and the IDs of the running jobs after it.
func bgCompletions(r *jobs.Registry) sdk.ArgumentCompletionsFunc {
	return func(prefix string) ([]sdk.AutocompleteItem, error) {
		if !strings.HasPrefix(prefix, "stop ") {
			if strings.HasPrefix("stop", prefix) { //nolint:gocritic // The typed prefix is matched against the full action.
				return []sdk.AutocompleteItem{{Value: "stop", Description: "Stop a running job"}}, nil
			}

			return nil, nil
		}

		var items []sdk.AutocompleteItem

		for _, job := range r.List() {
			if job.Snapshot().Running && strings.HasPrefix(job.ID, strings.TrimPrefix(prefix, "stop ")) {
				items = append(items, sdk.AutocompleteItem{Value: "stop " + job.ID, Description: "Stop a running job"})
			}
		}

		return items, nil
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
