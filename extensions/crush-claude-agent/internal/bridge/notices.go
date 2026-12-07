package bridge

import (
	"context"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/config"
	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/models"
	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/promptcapture"
)

// queueStartupNotices collects the defaults that silently cost the user something (no Opus 1M on Max). They are
// announced once, at the first bridge query rather than at startup: showing them persists a flag to the global config,
// and doing that for every session that merely has the extension installed would write the file needlessly.
func (b *Bridge) queueStartupNotices() {
	cfg := b.deps.Config
	if cfg.StartupNoticeShown == "" && (cfg.Provider == nil || cfg.Provider.Plan == nil) {
		b.pendingNotices = append(
			b.pendingNotices, `Are you using a Max plan? You need to set provider.plan to "max" to unlock 1M context in Opus.`,
		)
	}
}

// noticeRuleWidth is the width of the rule that closes the startup notice.
const noticeRuleWidth = 64

// showStartupNoticeOnce shows the pending notices as one message, because consecutive info notifies overwrite each
// other in the TUI. Outside the TUI they stay pending: hasUI is true in RPC mode too, but only a terminal user can act
// on them.
func (b *Bridge) showStartupNoticeOnce(host Host) {
	if host.Mode() != "tui" {
		return
	}

	b.mu.Lock()
	notices := b.pendingNotices
	b.pendingNotices = nil
	b.mu.Unlock()

	if len(notices) == 0 {
		return
	}

	path := config.GlobalConfigPath(b.deps.AgentDir)

	err := config.MarkStartupNoticeShown(b.deps.AgentDir, b.deps.Now().Format("2006-01-02"))
	if err != nil {
		b.debugf("startup notice: cannot record it as shown: %v", err)
	}
	// The inner reset drops back to the terminal default rather than the host's dim.
	title := "\x1b[33mWelcome to pi-claude-bridge\x1b[39m — settings live in " + path

	lines := []string{title}
	for _, n := range append(notices, "This message only appears once. See README.md for more.") {
		lines = append(lines, "• "+n)
	}

	lines = append(lines, strings.Repeat("─", noticeRuleWidth))
	host.Notify(strings.Join(lines, "\n"), "info")
}

// reportLeaks names whatever a settled session left behind in one greppable line. Every one of these should be empty
// once the last turn ends, and each costs something real: a retained context routes a later orphaned tool result into
// the delivery path and returns a stream nobody ends; a pending tool call is an MCP handler Claude Code is still
// waiting on; a live prompt stream is an unresolved ack.
func (b *Bridge) reportLeaks(label string) {
	contexts := b.liveContexts()
	pendingCalls, liveStreams := 0, 0

	for _, c := range contexts {
		c.mu.Lock()

		pendingCalls += len(c.pendingToolCalls)
		if c.promptStream != nil {
			liveStreams++
		}
		c.mu.Unlock()
	}

	if len(contexts) == 0 && pendingCalls == 0 && liveStreams == 0 {
		return
	}

	b.debugf(
		"WARNING: %s left state behind — contexts=%d pendingToolCalls=%d promptStreams=%d",
		label,
		len(contexts),
		pendingCalls,
		liveStreams,
	)
}

// Characters of the system prompt shown before and after the offset where a capture miss diverges.
const (
	missContextBefore = 40
	missContextAfter  = 60
)

// debugCaptureMiss logs why a system prompt matched no capture.
func (b *Bridge) debugCaptureMiss(d promptcapture.Diagnostic) {
	if len(d.Matches) == 0 {
		b.debugf(
			"prompt-capture: no match for %d-char system prompt. no known captures to compare against. known keys=0",
			len(d.SystemPrompt),
		)

		return
	}

	first := d.Matches[0]
	at := first.FirstDivergent
	from, to := max(at-missContextBefore, 0), min(at+missContextAfter, len(d.SystemPrompt))
	b.debugf(
		"prompt-capture: no match for %d-char system prompt. "+
			"closest known (%d-char) shares its first %d chars and diverges at offset %d: %q known keys=%d",
		len(d.SystemPrompt), len(first.Key), at, at, d.SystemPrompt[from:to], len(d.Matches),
	)
}

// LongContextSettings reads the plan facts that decide whether a [1m] id is served, for the provider registration and
// the bridge alike.
func LongContextSettings(p *config.ProviderConfig) models.LongContextSettings {
	s := models.LongContextSettings{Plan: "pro"}
	if p == nil {
		return s
	}

	if p.Plan != nil {
		s.Plan = *p.Plan
	}

	if p.LongContextExtraUsage != nil {
		s.LongContextExtraUsage = *p.LongContextExtraUsage
	}

	s.ForceTwoHundredK = p.ForceTwoHundredK

	return s
}

// DetectPlan asks Claude Code for the subscription behind its login, for when provider.plan is unset. A subscription
// the 1M rules don't know is not returned, so the notice still asks.
func DetectPlan(ctx context.Context, p *config.ProviderConfig) (string, error) {
	return DetectPlanIn(ctx, p, "")
}

// DetectPlanIn is DetectPlan for the login in configDir, an account profile's Claude config directory (pigpen).
func DetectPlanIn(ctx context.Context, p *config.ProviderConfig, configDir string) (string, error) {
	configured := ""
	if p != nil && p.PathToClaudeCodeExecutable != nil {
		configured = *p.PathToClaudeCodeExecutable
	}

	exe, err := ccproto.ResolveExecutable(configured)
	if err != nil {
		return "", err
	}

	sub, err := ccproto.SubscriptionTypeIn(ctx, exe, configDir)
	switch sub {
	case "pro", effortMax, "ultra", "team", "enterprise":
		return sub, err
	}

	return "", err
}

// SetFastMode turns Claude Code's fast mode on or off from the next turn on and updates host's footer; each turn spawns
// a fresh Claude Code, so a live query keeps the mode it started with.
func (b *Bridge) SetFastMode(host Host, on bool) {
	b.fastMode.Store(on)
	b.showStatus(host)
}

// FastMode reports whether the next turn asks Claude Code for fast mode.
func (b *Bridge) FastMode() bool { return b.fastMode.Load() }

// applyFastMode opts settings into fast mode. Claude Code under the SDK keeps fast mode off (sdk_opt_in_required)
// unless --settings carries fastMode; a model without fast mode ignores it.
func (b *Bridge) applyFastMode(settings map[string]any) {
	if b.fastMode.Load() {
		settings["fastMode"] = true
	}
}

// applyPromptCacheTTL passes provider.promptCacheTtl to Claude Code (setting added in 2.1.242). Only the live session
// gets it: isolated summary queries keep Claude Code's own choice.
func (b *Bridge) applyPromptCacheTTL(settings map[string]any) {
	if ttl := PromptCacheTTL(b.deps.Config.Provider); ttl != "" {
		settings["promptCacheTtl"] = ttl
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
// the generic table maps it to max); the table covers models without one and the levels a map leaves unnamed. A null
// entry means the level is unsupported on that model: no effort is sent, so Claude Code's own default applies. A map
// value is trusted only when it names a level Claude Code accepts. "" means no effort.
// thinkingDisabledForReasoning reports whether Claude Code should be told thinking is off. PiG sends no reasoning level
// when thinking is off, and Claude Code then applies its own default (thinking on). As pi-ai's Anthropic provider: only
// for reasoning models, and not when the model's thinkingLevelMap marks "off" unsupported (null), as on models that
// always think.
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
