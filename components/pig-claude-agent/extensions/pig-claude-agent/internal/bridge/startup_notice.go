package bridge

import (
	"context"
	"strings"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/config"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/modelpolicy"
)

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
			b.pendingNotices, `On a Claude Max plan, set provider.plan to "max" for Opus with 1M context.`,
		)
	}
}

// LongContextSettings reads whether the plan serves [1m] models.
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

// DetectPlanIn asks Claude Code for the subscription behind the login in configDir ("" for the default), for when
// provider.plan is unset.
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

// showStartupNoticeOnce joins the notices: each info notify overwrites the previous one.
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

	host.Notify(strings.Join(notices, "\n")+"\nSettings: "+path, "info")
}
