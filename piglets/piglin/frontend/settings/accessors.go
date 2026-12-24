package settings

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/icon"

	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/working"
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
	// ToastSeconds is how long a notice stays; a warning stays twice as long.
	ToastSeconds int `json:"toastSeconds,omitempty"`
	// GitSeconds is how often piglin-core looks at the working tree; only the extension reads it.
	GitSeconds int `json:"gitSeconds,omitempty"`
	// WorkingAnimation is the preset of the indicator shown while PiG works; "" is dots.
	WorkingAnimation string `json:"workingAnimation,omitempty"`
	// WorkingLabel is the indicator's text; "" is "Working".
	WorkingLabel string `json:"workingLabel,omitempty"`
	// ImageBlocks collapses a pasted image's path into one block; on unless the file turns it off.
	ImageBlocks *bool `json:"imageBlocks,omitempty"`
	// Theme is one of [style.Themes]; "" is auto.
	Theme string `json:"theme,omitempty"`
	// Accent is the colour of focus and links as "#rrggbb"; "" is the theme's.
	Accent string `json:"accent,omitempty"`
	// ReduceMotion stops the animations.
	ReduceMotion bool `json:"reduceMotion,omitempty"`
	// Icons is the icon set of pig-kit/icon: "unicode" (also ""), "nerd", "ascii" or "none".
	Icons string `json:"icons,omitempty"`
	// ToolBlocks is "compact" (also "") or "full".
	ToolBlocks string `json:"toolBlocks,omitempty"`
	// ContextGrid is "blocks" (also ""), "compact" or "off".
	ContextGrid string `json:"contextGrid,omitempty"`
	// QuotaWarnAt and QuotaCriticalAt are usage percentages for chip warnings.
	QuotaWarnAt     int `json:"quotaWarnAt,omitempty"`
	QuotaCriticalAt int `json:"quotaCriticalAt,omitempty"`
	// These show sections of the Quota overlay, on by default.
	QuotaCredits   *bool `json:"quotaCredits,omitempty"`
	QuotaModels    *bool `json:"quotaModels,omitempty"`
	QuotaHistory   *bool `json:"quotaHistory,omitempty"`
	QuotaAnalytics *bool `json:"quotaAnalytics,omitempty"`
	// LiveUsage updates the context figures while a message streams; on unless turned off.
	LiveUsage *bool `json:"liveUsage,omitempty"`
	// PinnedModels are the `provider/id` specs the model overlay lists first and Next and Previous model cycle first.
	PinnedModels []string `json:"pinnedModels,omitempty"`
	// ClosedProviders are the provider names whose models the model overlay hides under their header.
	ClosedProviders []string `json:"closedProviders,omitempty"`
}

// Defaults of the quota thresholds, in percent.
const (
	defaultWarnAt     = 70
	defaultCriticalAt = 90
	maxPercent        = 100
)

// WarnAt is the warning threshold in percent.
func (s Settings) WarnAt() int { return min(max(cmp.Or(s.QuotaWarnAt, defaultWarnAt), 1), maxPercent) }

// CriticalAt is the critical threshold in percent.
func (s Settings) CriticalAt() int {
	return min(max(cmp.Or(s.QuotaCriticalAt, defaultCriticalAt), 1), maxPercent)
}

// ShowLiveUsage reports whether the context figures follow a message while it streams; on unless the file turns it off.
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

// ThemeName is Theme, never empty or unknown.
func (s Settings) ThemeName() string {
	if slices.Contains(style.Themes(), s.Theme) {
		return s.Theme
	}

	return style.ThemeAuto
}

// IconSet is Icons, never empty: Unicode unless the file names another set.
func (s Settings) IconSet() string {
	if slices.Contains(icon.Sets(), s.Icons) {
		return s.Icons
	}

	return icon.Unicode
}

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

// Animation is the working indicator's preset, never empty: the still one with reduced motion.
func (s Settings) Animation() string {
	if s.ReduceMotion {
		return working.None
	}

	return working.Normalize(s.WorkingAnimation)
}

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
