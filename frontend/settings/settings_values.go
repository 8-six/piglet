package settings

import (
	"cmp"
	"strings"
	"time"

	"github.com/8-six/pig-crush/frontend/working"
)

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

// Contrast is SidebarContrast, never empty.
func (s Settings) Contrast() string {
	if s.SidebarContrast == ContrastNormal {
		return ContrastNormal
	}

	return ContrastDim
}

// Usage is UsageStyle, never empty.
func (s Settings) Usage() string {
	if s.UsageStyle == UsageCard {
		return UsageCard
	}

	return UsageCompact
}

// ToolRows is ToolLines or its default.
func (s Settings) ToolRows() int { return rows(s.ToolLines, DefaultToolLines) }

// ThinkingRows is ThinkingLines or its default.
func (s Settings) ThinkingRows() int { return rows(s.ThinkingLines, DefaultThinkingLines) }

// SidebarAllowed reports whether the sidebar may show.
func (s Settings) SidebarAllowed() bool { return s.Sidebar != SidebarNever }

// SidebarCells is SidebarWidth within its bounds, or the default.
func (s Settings) SidebarCells() int {
	if s.SidebarWidth <= 0 {
		return DefaultSidebarWidth
	}

	return min(max(s.SidebarWidth, MinSidebarWidth), MaxSidebarWidth)
}

// ShowGit reports whether git marks show.
func (s Settings) ShowGit() bool { return s.GitMarks == nil || *s.GitMarks }

// ShowStatuses reports whether extension statuses show in the help row.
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
