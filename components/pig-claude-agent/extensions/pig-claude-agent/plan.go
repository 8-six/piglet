package pigclaudeagent

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"sync"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/bridge"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/config"
)

// planCache keeps each account's plan in a file. A stored plan is used at once and checked in the background, so a
// change applies from the next start.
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

// lookup returns dir's plan from memory, the file or Claude Code.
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

// detect asks Claude Code and stores its answer. A failure is stored too, as an unknown plan that replaces none, so
// later starts do not wait for it again.
func (c *planCache) detect(dir string) (string, error) {
	plan, err := bridge.DetectPlanIn(context.Background(), c.provider, dir)
	if _, known := c.stored()[dir]; err == nil || !known {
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

// store writes dir's plan through a temporary file.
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

	_ = atomicfile.Write(c.path, data, planFileMode) // the next detection writes it again
}
