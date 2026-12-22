package bridge

import (
	"context"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/modelpolicy"
)

// noticeRuleWidth is the width of the rule that closes the startup notice.
const noticeRuleWidth = 64

// Characters of the system prompt shown before and after the offset where a capture miss diverges.
const (
	missContextBefore = 40
	missContextAfter  = 60
)

// queueStartupNotices collects the defaults that silently cost the user something (no Opus 1M on Max).
func (b *Bridge) queueStartupNotices() {
	cfg := b.deps.Config
	if cfg.StartupNoticeShown == "" && (cfg.Provider == nil || cfg.Provider.Plan == nil) {
		b.pendingNotices = append(
			b.pendingNotices, `Are you using a Max plan? You need to set provider.plan to "max" to unlock 1M context in Opus.`,
		)
	}
}

// LongContextSettings reads the plan facts that decide whether a [1m] id is served, for the provider registration and
// the bridge alike.
func LongContextSettings(p *config.ProviderConfig) modelpolicy.LongContextSettings {
	s := modelpolicy.LongContextSettings{Plan: "pro"}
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

// DetectPlan asks Claude Code for the subscription behind its login, for when provider.plan is unset.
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

// showStartupNoticeOnce shows the pending notices as one message, because consecutive info notifies overwrite each
// other in the TUI.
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
