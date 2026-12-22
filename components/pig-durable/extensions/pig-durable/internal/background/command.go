package background

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/jobs"
)

var (
	errBGUsage      = errors.New("usage: /bg stop <id>")
	errNoRunningJob = errors.New("no running background job")
)

// bgCommand is /bg: without arguments it promotes the running foreground command, and "stop <id>" ends a running job.
func bgCommand(r *jobs.Registry) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		fields := strings.Fields(args)
		if len(fields) == 0 {
			notifyPromotion(ctx, r)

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

// promote moves the running foreground command to the background.
func promote(r *jobs.Registry) (text, level string) {
	for _, job := range r.List() {
		if job.Promote() {
			return "Background job " + job.ID, "info"
		}
	}

	return "No foreground bash command is running.", "warning"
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
