package ccproto

import (
	"context"
	"os/exec"
	"sync"
	"time"
)

// probe is a short run of the CLI whose output is read.
type probe struct {
	context.Context //nolint:containedctx // the probe is the scope of this context

	cancel context.CancelFunc
	done   chan struct{}
}

//nolint:gochecknoglobals // EndProbes reaches every probe of the process
var (
	probesMu sync.Mutex              // guards probes
	probes   = map[*probe]struct{}{} // the running ones
)

// newProbe starts the time of a probe. The caller ends it.
func newProbe(ctx context.Context, limit time.Duration) *probe {
	ctx, cancel := context.WithTimeout(ctx, limit)
	p := &probe{Context: ctx, cancel: cancel, done: make(chan struct{})}

	probesMu.Lock()
	defer probesMu.Unlock()

	probes[p] = struct{}{}

	return p
}

// EndProbes ends the running probes and returns once they are gone. They are not in the terminal's process group, so
// closing the terminal does not reach them.
func EndProbes() {
	probesMu.Lock()

	running := make([]*probe, 0, len(probes))
	for p := range probes {
		running = append(running, p)
	}
	probesMu.Unlock()

	for _, p := range running {
		p.cancel()
		<-p.done
	}
}

// command is the CLI run of the probe. What the CLI started ends with it when the probe's time is up.
func (p *probe) command(name string, args ...string) *exec.Cmd {
	//nolint:gosec // G204: the executable is the configured Claude Code CLI
	cmd := exec.CommandContext(p, name, args...)
	cmd.WaitDelay = time.Second // a process that left the group can keep stdout open after the kill

	killGroup(cmd)

	return cmd
}

func (p *probe) end() {
	probesMu.Lock()
	defer probesMu.Unlock()

	delete(probes, p)
	p.cancel()
	close(p.done)
}
