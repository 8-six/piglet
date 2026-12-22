package settings

import (
	"cmp"
	"strings"
	"time"

	"github.com/8-six/truffle/frontend/working"
)

// Settings is the file's content. A pointer marks a flag that is on unless the file turns it off.
type Settings struct {
	// ToolLines is how many rows of a tool card show before it collapses.
	ToolLines int `json:"toolLines,omitempty"`
	// ThinkingLines is how many rows of a thinking box show before it collapses.
	ThinkingLines int `json:"thinkingLines,omitempty"`
	// GitMarks shows the git status after the branch.
	GitMarks *bool `json:"gitMarks,omitempty"`
	// HelpStatus shows extension statuses, such as plan usage, on the top border.
	HelpStatus *bool `json:"helpStatus,omitempty"`
	// ToastSeconds is how long a notice stays on the top border.
	ToastSeconds int `json:"toastSeconds,omitempty"`
	// GitSeconds is how often truffle-core looks at the working tree; only the extension reads it.
	GitSeconds int `json:"gitSeconds,omitempty"`
	// WorkingAnimation is the preset of the indicator shown while PiG works; "" is shimmer.
	WorkingAnimation string `json:"workingAnimation,omitempty"`
	// WorkingLabel is the indicator's text; "" is "Working".
	WorkingLabel string `json:"workingLabel,omitempty"`
	// ImageBlocks collapses a pasted image's path into one block; on unless the file turns it off.
	ImageBlocks *bool `json:"imageBlocks,omitempty"`
	// ThemeSwatches shows a row of each theme's colours in the theme picker; on unless the file turns it off.
	ThemeSwatches *bool `json:"themeSwatches,omitempty"`
	// ToolBlocks is "compact" (also "") or "full".
	ToolBlocks string `json:"toolBlocks,omitempty"`
	// ContextGrid is "blocks" (also ""), "compact" or "off".
	ContextGrid string `json:"contextGrid,omitempty"`
	// QuotaFetch lets truffle-core's quota package ask a provider for its quota; off unless the file turns it
	// on.
	QuotaFetch *bool `json:"quotaFetch,omitempty"`
	// QuotaOpenRouter enables OpenRouter quota requests.
	QuotaOpenRouter *bool `json:"quotaOpenRouter,omitempty"`
	// QuotaAnthropic enables Anthropic quota requests.
	QuotaAnthropic *bool `json:"quotaAnthropic,omitempty"`
	// QuotaKimi, QuotaZai, QuotaSynthetic, QuotaGrok, QuotaOllama, QuotaOpenCodeGo and QuotaCommandCode enable the
	// quota requests of those providers; off unless the file turns them on.
	QuotaKimi        *bool `json:"quotaKimi,omitempty"`
	QuotaZai         *bool `json:"quotaZai,omitempty"`
	QuotaSynthetic   *bool `json:"quotaSynthetic,omitempty"`
	QuotaGrok        *bool `json:"quotaGrok,omitempty"`
	QuotaOllama      *bool `json:"quotaOllama,omitempty"`
	QuotaOpenCodeGo  *bool `json:"quotaOpenCodeGo,omitempty"`
	QuotaCommandCode *bool `json:"quotaCommandCode,omitempty"`
	// QuotaWarnAt and QuotaCriticalAt are usage percentages for chip warnings.
	QuotaWarnAt     int `json:"quotaWarnAt,omitempty"`
	QuotaCriticalAt int `json:"quotaCriticalAt,omitempty"`
	// QuotaMinutes is the time between two fetches; 0 is the default.
	QuotaMinutes int `json:"quotaMinutes,omitempty"`
	// QuotaCredits, QuotaModels, QuotaHistory and QuotaAnalytics show those sections of the Quota overlay; on unless
	// the file turns them off.
	QuotaCredits   *bool `json:"quotaCredits,omitempty"`
	QuotaModels    *bool `json:"quotaModels,omitempty"`
	QuotaHistory   *bool `json:"quotaHistory,omitempty"`
	QuotaAnalytics *bool `json:"quotaAnalytics,omitempty"`
	// LiveUsage updates the context figures while a message streams; on unless turned off.
	LiveUsage *bool `json:"liveUsage,omitempty"`
	// PinnedModels are the `provider/id` specs the model overlay lists first and Next and Previous Model cycle first.
	PinnedModels []string `json:"pinnedModels,omitempty"`
}

// Defaults and bounds of the quota refresh, in minutes.
const (
	DefaultQuotaMinutes = 5
	defaultWarnAt       = 70
	defaultCriticalAt   = 90
	maxPercent          = 100
	MinQuotaMinutes     = 1
	MaxQuotaMinutes     = 60
)

// WarnAt is the warning threshold in percent.
func (s Settings) WarnAt() int { return min(max(cmp.Or(s.QuotaWarnAt, defaultWarnAt), 1), maxPercent) }

// CriticalAt is the critical threshold in percent.
func (s Settings) CriticalAt() int {
	return min(max(cmp.Or(s.QuotaCriticalAt, defaultCriticalAt), 1), maxPercent)
}

// FetchQuota reports whether a provider may be asked for its quota; off unless the file says so.
func (s Settings) FetchQuota() bool { return s.QuotaFetch != nil && *s.QuotaFetch }

// QuotaEvery is the minutes between two fetches.
func (s Settings) QuotaEvery() int {
	return min(max(cmp.Or(s.QuotaMinutes, DefaultQuotaMinutes), MinQuotaMinutes), MaxQuotaMinutes)
}

// ShowLiveUsage reports whether the context figures follow a streaming message.
func (s Settings) ShowLiveUsage() bool { return s.LiveUsage == nil || *s.LiveUsage }

// HiddenQuotaSections names the sections of the Quota overlay the settings turn off.
func (s Settings) HiddenQuotaSections() map[string]bool {
	hidden := map[string]bool{}

	for name, shown := range map[string]*bool{
		"credits": s.QuotaCredits, "models": s.QuotaModels, "history": s.QuotaHistory, "analytics": s.QuotaAnalytics,
	} {
		if shown != nil && !*shown {
			hidden[name] = true
		}
	}

	return hidden
}

// Grid is ContextGrid, never empty or unknown.
func (s Settings) Grid() string {
	switch s.ContextGrid {
	case GridCompact, GridOff:
		return s.ContextGrid
	default:
		return GridBlocks
	}
}

// ImageChips reports whether a pasted image's path shows as one block.
func (s Settings) ImageChips() bool { return s.ImageBlocks == nil || *s.ImageBlocks }

// ShowSwatches reports whether the theme picker shows each theme's colours.
func (s Settings) ShowSwatches() bool { return s.ThemeSwatches == nil || *s.ThemeSwatches }

// Blocks is ToolBlocks, never empty.
func (s Settings) Blocks() string {
	if s.ToolBlocks == BlocksFull {
		return BlocksFull
	}

	return BlocksCompact
}

// ToolRows is ToolLines or its default.
func (s Settings) ToolRows() int { return rows(s.ToolLines, DefaultToolLines) }

// ThinkingRows is ThinkingLines or its default.
func (s Settings) ThinkingRows() int { return rows(s.ThinkingLines, DefaultThinkingLines) }

// ShowGit reports whether git marks show.
func (s Settings) ShowGit() bool { return s.GitMarks == nil || *s.GitMarks }

// ShowStatuses reports whether extension statuses show on the top border.
func (s Settings) ShowStatuses() bool { return s.HelpStatus == nil || *s.HelpStatus }

// Animation is the working indicator's preset, never empty.
func (s Settings) Animation() string { return working.Normalize(s.WorkingAnimation) }

// Label is the working indicator's text, never empty.
func (s Settings) Label() string {
	return cmp.Or(strings.TrimSpace(s.WorkingLabel), working.DefaultLabel)
}

// ToastLife is how long a notice stays.
func (s Settings) ToastLife() time.Duration {
	if s.ToastSeconds <= 0 {
		return DefaultToastSeconds * time.Second
	}

	return time.Duration(min(s.ToastSeconds, maxSeconds)) * time.Second
}

func rows(set, fallback int) int {
	if set <= 0 {
		return fallback
	}

	return min(set, maxLines)
}
