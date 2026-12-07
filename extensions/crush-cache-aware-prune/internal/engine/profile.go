package engine

import (
	"strings"
	"time"
)

// profile is the cache economics of one provider and model, as multiples of its base input price.
type profile struct {
	Name string // where the numbers came from
	// Read and Write price a cached and a cache-written token against an uncached one; Write 1 means no premium.
	Read, Write float64
	// TTL is how long an unused entry is assumed to live; an unknown TTL is taken long, since calling a warm cache cold
	// would break it.
	TTL time.Duration
	// Known is false when the prices are guesses; then prunes wait for a cold cache or an invalidation.
	Known bool
}

// Model is the part of PiG's model metadata a profile reads; prices are per million tokens, zero on a subscription.
type Model struct {
	Provider, ID                 string
	Input, CacheRead, CacheWrite float64
}

// The Anthropic prompt cache TTLs and write premiums (platform.claude.com/docs/en/build-with-claude/prompt-caching).
const (
	shortTTL         = 5 * time.Minute
	longTTL          = time.Hour
	anthropicWrite5m = 1.25
	anthropicWrite1h = 2.0

	providerClaudeBridge = "claude-bridge"
)

// anthropicRead is the cache read multiple of the Claude families whose rate is not the usual 0.1x.
//
//nolint:gochecknoglobals // read-only table
var anthropicRead = []struct {
	prefix string
	read   float64
}{
	{"claude-fable-5-1", 0.025},
	{"claude-fable-5-2", 0.025},
	{"claude-mythos-5-1", 0.025},
	{"claude-mythos-5-2", 0.025},
	{"claude-opus-5-5", 0.05},
	{"claude-sonnet-5-5", 0.05},
}

// resolve picks the profile of a model; observedTTL, the TTL of the last cache write (0 when none), wins over every
// assumption.
func resolve(m Model, observedTTL time.Duration) profile {
	p := resolveDefault(m)

	if observedTTL > 0 {
		p.TTL = observedTTL

		if isClaude(m) {
			p.Write = anthropicWrite5m
			if observedTTL >= longTTL {
				p.Write = anthropicWrite1h
			}
		}
	}

	return p
}

func resolveDefault(m Model) profile {
	switch {
	case m.Provider == providerClaudeBridge:
		// Claude Code on a subscription caches the main conversation for one hour within plan usage; the bridge reports
		// no prices, so the Claude table is used.
		return profile{
			Name: "claude-bridge (subscription, 1h)", Read: claudeRead(m.ID), Write: anthropicWrite1h, TTL: longTTL,
			Known: true,
		}
	case isClaude(m):
		return profile{
			Name: m.Provider + " (Claude, 5m)", Read: claudeRead(m.ID), Write: anthropicWrite5m, TTL: shortTTL,
			Known: true,
		}
	case m.Input > 0 && m.CacheRead > 0:
		write := 1.0
		if m.CacheWrite > 0 {
			write = m.CacheWrite / m.Input
		}

		return profile{
			Name: m.Provider + " (registry prices)", Read: m.CacheRead / m.Input, Write: write, TTL: longTTL,
			Known: true,
		}
	default:
		return profile{
			Name: m.Provider + " (unknown cache pricing)", Read: defaultRead, Write: anthropicWrite5m, TTL: longTTL,
		}
	}
}

// isClaude covers OpenCode Zen and Go too: they serve Claude through an Anthropic-compatible endpoint at its prices.
func isClaude(m Model) bool { return strings.HasPrefix(baseID(m.ID), "claude-") }

func claudeRead(id string) float64 {
	id = baseID(id)

	for _, r := range anthropicRead {
		if strings.HasPrefix(id, r.prefix) {
			return r.read
		}
	}

	return defaultRead
}

// baseID drops a provider prefix ("anthropic/") and a context suffix ("[1m]").
func baseID(id string) string {
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}

	if i := strings.Index(id, "["); i >= 0 {
		id = id[:i]
	}

	return strings.ToLower(id)
}

// observedTTL reads the TTL from one response's usage: a 1-hour write means the 1-hour TTL, any other write the
// 5-minute one. ok is false when the response wrote nothing or did not break the write down.
func observedTTL(cacheWrite, cacheWrite1h int, has1h bool) (time.Duration, bool) {
	switch {
	case cacheWrite <= 0 || !has1h:
		return 0, false
	case cacheWrite1h > 0:
		return longTTL, true
	default:
		return shortTTL, true
	}
}
