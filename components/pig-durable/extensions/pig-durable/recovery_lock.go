package pigdurable

import (
	"path/filepath"

	"github.com/8-six/piglin/extensions/pig-kit/appdir"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// lock takes the session's lock; a session without a file has nothing another process could resume.
func (r *recovery) lock(ctx sdk.Context) bool {
	file, err := ctx.GetSessionFile()
	if err != nil || file == nil || *file == "" {
		return false
	}

	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return false
	}

	r.unlock()

	release, held, err := lockSession(filepath.Join(appdir.State(dir, "pig-durable"), "locks"), *file)
	if err != nil {
		report(ctx, err)

		return false
	}

	if !held {
		ctx.Notify("Another PiG has this session open: its interrupted work was left alone.", "warning")

		return false
	}

	r.mu.Lock()
	r.release = release
	r.mu.Unlock()

	return true
}

func (r *recovery) unlock() {
	r.mu.Lock()
	release := r.release
	r.release = nil
	r.mu.Unlock()

	if release != nil {
		release()
	}
}
