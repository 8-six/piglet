package pigclaudeagent

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"sync"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/bridge"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
)

// planCache knows each account profile's plan, as `claude auth status` reports it in that profile's directory. The
// answer is kept in a file, so only the first start waits for Claude Code: a stored plan is used at once and asked for
// again in the background, and a changed plan applies from the next start.
type planCache struct {
	provider *config.ProviderConfig
	// path is the file the plans are stored in; "" keeps them in memory only.
	path string

	mu    sync.Mutex // guards plans
	plans map[string]string

	fileMu  sync.Mutex // serializes rewrites of the file
	refresh sync.WaitGroup
}

// newPlanCache returns the cache stored at path.
func newPlanCache(p *config.ProviderConfig, path string) *planCache {
	return &planCache{provider: p, path: path, plans: map[string]string{}}
}

// forDir is the plan of the login in dir ("" for the process's own), and false when the cache is off.
func (c *planCache) forDir(dir string) (string, bool) {
	if c == nil {
		return "", false
	}

	plan, _ := c.lookup(dir) // an undetected plan is "", which the bridge takes as unknown

	return plan, true
}

// lookup is the plan of the login in dir, from memory, from the file or from Claude Code. The error is Claude Code's,
// for a plan that had to be asked for; such an answer is not stored.
func (c *planCache) lookup(dir string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if plan, ok := c.plans[dir]; ok {
		return plan, nil
	}

	if plan, ok := c.stored()[dir]; ok {
		c.plans[dir] = plan
		c.refresh.Go(func() { _, _ = c.detect(dir) }) // the stored plan stays when Claude Code cannot answer

		return plan, nil
	}

	plan, err := c.detect(dir)
	c.plans[dir] = plan

	return plan, err
}

// detect asks Claude Code and stores its answer.
func (c *planCache) detect(dir string) (string, error) {
	plan, err := bridge.DetectPlanIn(context.Background(), c.provider, dir)
	if err == nil {
		c.store(dir, plan)
	}

	return plan, err
}

// stored is the file's plans by directory; a missing or broken file holds none.
func (c *planCache) stored() map[string]string {
	plans := map[string]string{}
	if c.path == "" {
		return plans
	}

	data, err := os.ReadFile(c.path)
	if err == nil {
		var read map[string]string
		if json.Unmarshal(data, &read) == nil {
			maps.Copy(plans, read)
		}
	}

	return plans
}

const (
	planDirMode  = 0o750
	planFileMode = 0o600
)

// store writes dir's plan into the file through a temporary one, so a reader never sees half of it. A plan that cannot
// be stored is detected again at the next start.
func (c *planCache) store(dir, plan string) {
	if c.path == "" {
		return
	}

	c.fileMu.Lock()
	defer c.fileMu.Unlock()

	plans := c.stored()
	if old, ok := plans[dir]; ok && old == plan {
		return
	}

	plans[dir] = plan

	data, err := json.Marshal(plans)
	if err != nil || os.MkdirAll(filepath.Dir(c.path), planDirMode) != nil {
		return
	}

	tmp := c.path + ".tmp"
	if os.WriteFile(tmp, data, planFileMode) == nil {
		_ = os.Rename(tmp, c.path) // the next detection writes it again
	}
}
