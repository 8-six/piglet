package pigbackground

// Prototype for the mixed look (TRUFFLE_STYLE=mix): the running background jobs as a status line the frontend lifts
// next to the composer. Not part of the shipped package.

import (
	"fmt"
	"strings"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-background/internal/jobs"
)

const statusKey = "pig-background"

// The jobs of the one running extension, shared by its tool and its session hooks.
var (
	jobsMu   sync.Mutex               //nolint:gochecknoglobals // guards commands and registry
	commands = map[*jobs.Job]string{} //nolint:gochecknoglobals // the command each job runs
	registry *jobs.Registry           //nolint:gochecknoglobals // the session's registry, set on session start
)

// remember keeps the command a job runs, for the status line.
func remember(job *jobs.Job, command string) {
	jobsMu.Lock()
	defer jobsMu.Unlock()

	commands[job] = command
}

// publishJobs sets "bg: 2 jobs · sleep 90, make test" while background jobs run, and clears it when none does.
func publishJobs(ctx sdk.Context, r *jobs.Registry) {
	jobsMu.Lock()
	if r != nil {
		registry = r
	}

	r = registry

	var running []string

	if r != nil {
		for _, job := range r.List() {
			s := job.Snapshot()
			if s.Running && s.Background {
				running = append(running, firstLine(commands[job]))
			}
		}
	}
	jobsMu.Unlock()

	if len(running) == 0 {
		ctx.SetStatus(statusKey, "")

		return
	}

	noun := "job"
	if len(running) > 1 {
		noun = "jobs"
	}

	ctx.SetStatus(statusKey, fmt.Sprintf("bg: %d %s · %s", len(running), noun, strings.Join(running, ", ")))
}

func firstLine(command string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(command), "\n")

	return line
}
