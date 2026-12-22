package bridge

import (
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
)

// applyFastMode opts settings into fast mode.
func (b *Bridge) applyFastMode(settings map[string]any) {
	if b.fastMode.Load() {
		settings["fastMode"] = true
	}
}

// PromptCacheTTL is the valid provider.promptCacheTtl, or "" when unset or invalid.
func PromptCacheTTL(p *config.ProviderConfig) string {
	if p == nil || p.PromptCacheTTL == nil {
		return ""
	}

	switch *p.PromptCacheTTL {
	case "1h", "5m":
		return *p.PromptCacheTTL
	}

	return ""
}

// reasoningToEffort maps a pi reasoning level to a Claude Code effort level, "" for an unknown level.
func reasoningToEffort(level string) string {
	switch level {
	case "minimal", effortLow:
		return effortLow
	case effortMedium:
		return effortMedium
	case effortHigh:
		return effortHigh
	case "xhigh", effortMax:
		return effortMax
	default:
		return ""
	}
}

// validEffort reports whether Claude Code accepts effort as a level.
func validEffort(effort string) bool {
	switch effort {
	case effortLow, effortMedium, effortHigh, "xhigh", effortMax:
		return true
	default:
		return false
	}
}

// effortForReasoning prefers the model's own thinkingLevelMap (per-model overrides, e.g. routing xhigh to xhigh where
// the generic table maps it to max); the table covers models without one and the levels a map leaves unnamed.
func thinkingDisabledForReasoning(model map[string]any, reasoning any) bool {
	if str(reasoning) != "" {
		return false
	}

	if !typed[bool](model["reasoning"]) {
		return false
	}

	off, present := obj(model["thinkingLevelMap"])["off"]

	return !present || off != nil
}

func effortForReasoning(model map[string]any, reasoning any) string {
	level := str(reasoning)
	if level == "" {
		return ""
	}

	mapped, present := obj(model["thinkingLevelMap"])[level]
	if !present {
		return reasoningToEffort(level)
	}

	if effort, ok := mapped.(string); ok && validEffort(effort) {
		return effort
	}

	return ""
}

// applyPromptCacheTTL passes provider.promptCacheTtl to Claude Code (setting added in 2.1.242).
func (b *Bridge) applyPromptCacheTTL(settings map[string]any) {
	if ttl := PromptCacheTTL(b.deps.Config.Provider); ttl != "" {
		settings["promptCacheTtl"] = ttl
	}
}

// claudeMdExcludes keeps Claude Code from loading instruction files pi already forwards.
var claudeMdExcludes = []string{"**/CLAUDE.md", "**/AGENTS.md", "**/.claude/rules/**"} //nolint:gochecknoglobals
