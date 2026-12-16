package engine

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	defaultRead = 0.1

	shortTTL = 5 * time.Minute
	longTTL  = time.Hour

	anthropicWrite5m = 1.25
	anthropicWrite1h = 2.0

	subscriptionRead  = 0.025
	subscriptionWrite = 1.25

	providerClaudeBridge = "claude"

	maxDynamicHorizon = 100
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

// anthropicRead is the cache read multiple of the Claude families whose rate is not the usual 0.1x.
var anthropicRead = []struct { //nolint:gochecknoglobals // read-only table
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

// resolve picks the profile of a model; observedTTL, the TTL of the last cache write (0 when none), wins over the
// provider's default TTL. The subscription write premium stays 1.25 for both TTLs.
func resolve(m Model, observedTTL time.Duration) profile {
	p := resolveDefault(m)

	if observedTTL > 0 {
		p.TTL = observedTTL

		if isClaude(m) && m.Provider != providerClaudeBridge {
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
		// no prices, so the subscription table is used.
		return profile{
			Name: "claude (subscription)", Read: subscriptionRead, Write: subscriptionWrite, TTL: longTTL,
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

// moment is what is known about the cache right before a request.
type moment struct {
	Since       time.Duration // since the last response started; 0 when there was none
	Invalidated bool          // the cached prefix is lost anyway: compaction, model change, or manual action
	Forced      bool          // /prune now
}

// freeFor reports whether a change can ride along without paying a warm cache rebuild.
func (m moment) freeFor(p profile) bool {
	return m.Forced || m.Invalidated || (m.Since > 0 && m.Since > p.TTL+coldSlack)
}

// verdict is the gate's decision and why, with the numbers it was computed from.
type verdict struct {
	Apply  bool
	Reason string
	Warm   bool // applied while the cache was warm, paying for a rebuild

	Horizon int
	Removed int
	Tail    int
	Margin  float64
	Saving  float64 // horizon * removed * Read
	Rebuild float64 // margin * tail * (Write - Read)
	Paid    int     // cache-write token-equivalents paid when applied warm
}

// gateOptions are the gate's settings.
type gateOptions struct {
	Horizon    int
	Margin     float64
	WarmPrunes bool
}

// coldSlack is added to the TTL before the cache counts as cold: the TTL runs from the start of the last request and
// Since is measured from the timestamp of the last message, so this errs towards warm.
const coldSlack = 30 * time.Second

// dynamicHorizon computes min(100, (cap - context) / growth) and falls back to the configured horizon when growth is
// unknown.
func dynamicHorizon(capTokens, contextTokens, growth, fallback int) int {
	fallback = min(max(fallback, 1), maxDynamicHorizon)
	if growth <= 0 || capTokens <= 0 {
		return fallback
	}

	h := max((capTokens-contextTokens)/growth, 0)

	return min(h, maxDynamicHorizon)
}

// horizonFor selects the dynamic horizon when the context cap is enabled and has a limit, or the configured horizon
// otherwise.
func horizonFor(cfg Settings, contextTokens, growth, window int, host CompactionSettings) int {
	fallback := min(max(cfg.Gate.Horizon, 1), maxDynamicHorizon)
	if !cfg.ContextCap.Enabled {
		return fallback
	}

	limit := cfg.CapLimit(window, host)
	if limit <= 0 {
		return fallback
	}

	return dynamicHorizon(limit, contextTokens, growth, fallback)
}

// decide applies a change when it costs no cache rebuild (cold, already invalidated, or forced) or, while warm, when
// the reads it saves over the horizon exceed the rebuild by the margin:
//
//	Horizon x removed x Read  >=  Margin x tail x (Write - Read)
//
// Prices are multiples of the input price, so the rule holds for money and for plan usage alike.
func decide(p profile, m moment, removed, tail int, o gateOptions) verdict {
	v := verdict{
		Horizon: o.Horizon, Removed: removed, Tail: tail, Margin: o.Margin,
		Saving:  float64(o.Horizon) * float64(removed) * p.Read,
		Rebuild: o.Margin * float64(tail) * (p.Write - p.Read),
		Paid:    int(math.Round(float64(tail) * (p.Write - p.Read))),
	}

	switch {
	case removed <= 0:
		v.Reason = "nothing to prune"

		return v
	case m.Forced:
		v.Apply, v.Reason = true, "forced by /prune now"

		return v
	case m.Invalidated:
		v.Apply, v.Reason = true, "the cache was invalidated anyway"

		return v
	case m.Since > 0 && m.Since > p.TTL+coldSlack:
		v.Apply = true
		v.Reason = fmt.Sprintf("the cache is cold (idle %s, TTL %s)", m.Since.Round(time.Second), p.TTL)

		return v
	case !o.WarmPrunes:
		v.Reason = "cache warm; waiting for a free moment"

		return v
	case !p.Known:
		v.Reason = "cache warm and its pricing unknown; waiting for a free moment"

		return v
	}

	if v.Saving >= v.Rebuild {
		v.Apply, v.Warm = true, true
		v.Reason = fmt.Sprintf("saving %.0f >= rebuild %.0f token-equivalents", v.Saving, v.Rebuild)
	} else {
		v.Reason = fmt.Sprintf("cache warm; saving %.0f < rebuild %.0f token-equivalents", v.Saving, v.Rebuild)
	}

	return v
}
