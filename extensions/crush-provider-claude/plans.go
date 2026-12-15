package crushproviderclaude

import (
	"context"
	"sync"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
)

// planCache detects each account profile's plan once, with `claude auth status` in that profile's directory.
type planCache struct {
	provider *config.ProviderConfig
	// startup is the plan detected at load, for the process's own directory.
	startup string

	mu    sync.Mutex // guards plans
	plans map[string]string
}

// newPlanCache returns the cache, or nil when provider.plan is configured: a configured plan wins for every profile.
//
//nolint:revive // the shape follows the reference
func newPlanCache(p *config.ProviderConfig, configured bool) *planCache {
	if configured {
		return nil
	}

	c := &planCache{provider: p, plans: map[string]string{}}
	if p != nil && p.Plan != nil {
		c.startup = *p.Plan
	}

	return c
}

// forDir is the plan of the login in dir ("" for the process's own), and false when the cache is off. A failed
// detection gives "" (unknown) and is not retried in this process.
func (c *planCache) forDir(dir string) (string, bool) {
	if c == nil {
		return "", false
	}

	if dir == "" {
		return c.startup, true
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if plan, ok := c.plans[dir]; ok {
		return plan, true
	}

	plan, _ := bridge.DetectPlanIn(context.Background(), c.provider, dir)
	c.plans[dir] = plan

	return plan, true
}
