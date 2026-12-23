package pigclaudeagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/accounts"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/bridge"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/ccproto"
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

// apply sets cfg's plan to the default login's and reports whether an account can be used.
func (c *planCache) apply(cfg *config.Config, agentDir string) (loggedIn bool) {
	plan, err := c.lookup("")
	if errors.Is(err, ccproto.ErrLoggedOut) { // an account profile has a login of its own
		profiles, _ := accounts.Load(config.ReadPath(agentDir)) // a broken file has none

		return len(profiles.Profiles) > 0
	}

	if err != nil {
		cfg.Problems = append(cfg.Problems, fmt.Sprintf("claude-bridge: plan detection failed: %v", err))
	}

	if plan != "" {
		cfg.Provider.Plan = &plan
	}

	return true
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
// later starts do not wait for it again. A missing login is forgotten instead: each start asks until there is one.
func (c *planCache) detect(dir string) (string, error) {
	plan, err := bridge.DetectPlanIn(context.Background(), c.provider, dir)
	if errors.Is(err, context.Canceled) { // PiG quits; that says nothing about the plan
		return "", err
	}

	if errors.Is(err, ccproto.ErrLoggedOut) || errors.Is(err, exec.ErrNotFound) {
		c.rewrite(func(plans map[string]string) { delete(plans, dir) })

		return "", err
	}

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

// store keeps dir's plan in the file.
func (c *planCache) store(dir, plan string) {
	c.rewrite(func(plans map[string]string) { plans[dir] = plan })
}

// rewrite applies change to the file's plans, through a temporary file and only when they differ.
func (c *planCache) rewrite(change func(plans map[string]string)) {
	if c.path == "" {
		return
	}

	c.fileMu.Lock()
	defer c.fileMu.Unlock()

	old := c.stored()
	plans := maps.Clone(old)
	change(plans)

	if maps.Equal(old, plans) {
		return
	}

	data, err := json.Marshal(plans)
	if err != nil || os.MkdirAll(filepath.Dir(c.path), planDirMode) != nil {
		return
	}

	_ = atomicfile.Write(c.path, data, planFileMode) // the next detection writes it again
}
