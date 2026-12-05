// Package settings reads pig-crush's own settings file, <agentDir>/pig-crush/settings.json. The crush extension writes
// it (the picker on ctrl+,); a missing file, a missing key or a zero value means the default, which is how pig-crush
// looked before the file existed.
package settings

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/8-six/pig-crush/frontend/working"
)

// Defaults of the rows and times a setting leaves unset.
const (
	DefaultToolLines     = 10 // Crush's responseContextHeight
	DefaultThinkingLines = 10
	DefaultToastSeconds  = 5 // Crush's DefaultStatusTTL

	// DefaultSidebarWidth is the sidebar's width unless set; MinSidebarWidth and MaxSidebarWidth bound it.
	DefaultSidebarWidth = 40
	MinSidebarWidth     = 24
	MaxSidebarWidth     = 60

	maxLines   = 200
	maxSeconds = 600

	// SidebarNever keeps the compact header at any size; any other value is the automatic layout.
	SidebarNever = "never"
)

// Settings is the file's content. A pointer marks a flag that is on unless the file turns it off.
type Settings struct {
	// ToolLines is how many rows of a tool card show before it collapses.
	ToolLines int `json:"toolLines,omitempty"`
	// ThinkingLines is how many rows of a thinking box show before it collapses.
	ThinkingLines int `json:"thinkingLines,omitempty"`
	// Sidebar is "auto" (the sidebar when the terminal is large enough) or "never".
	Sidebar string `json:"sidebar,omitempty"`
	// SidebarWidth is the sidebar's width in cells, padding included.
	SidebarWidth int `json:"sidebarWidth,omitempty"`
	// GitMarks shows the git status after the branch.
	GitMarks *bool `json:"gitMarks,omitempty"`
	// HelpStatus shows extension statuses, such as plan usage, in the help row.
	HelpStatus *bool `json:"helpStatus,omitempty"`
	// ToastSeconds is how long a notice stays over the help row.
	ToastSeconds int `json:"toastSeconds,omitempty"`
	// GitSeconds is how often the crush extension looks at the working tree; only the extension reads it.
	GitSeconds int `json:"gitSeconds,omitempty"`
	// WorkingAnimation is the preset of the indicator shown while PiG works; "" is shimmer.
	WorkingAnimation string `json:"workingAnimation,omitempty"`
	// WorkingLabel is the indicator's text; "" is "Working".
	WorkingLabel string `json:"workingLabel,omitempty"`
	// SidebarContrast is "dim" (the sidebar recedes; also "") or "normal".
	SidebarContrast string `json:"sidebarContrast,omitempty"`
	// UsageStyle is "compact" (also "") or "card".
	UsageStyle string `json:"usageStyle,omitempty"`
	// ImageBlocks collapses a pasted image's path into one block; on unless the file turns it off.
	ImageBlocks *bool `json:"imageBlocks,omitempty"`
	// ThemeSwatches shows a row of each theme's colours in the theme picker; on unless the file turns it off.
	ThemeSwatches *bool `json:"themeSwatches,omitempty"`
	// ToolBlocks is "compact" (also "") or "full".
	ToolBlocks string `json:"toolBlocks,omitempty"`
	// ContextGrid is "blocks" (also ""), "compact" or "off".
	ContextGrid string `json:"contextGrid,omitempty"`
}

// Choices of SidebarContrast and UsageStyle.
const (
	ContrastDim    = "dim"
	ContrastNormal = "normal"
	UsageCompact   = "compact"
	UsageCard      = "card"
	BlocksCompact  = "compact"
	BlocksFull     = "full"
	GridBlocks     = "blocks"
	GridCompact    = "compact"
	GridOff        = "off"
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

// Path is the settings file under the agent directory; "" when the directory is unknown.
func Path(agentDir string) string {
	if agentDir == "" {
		return ""
	}

	return filepath.Join(agentDir, "pig-crush", "settings.json")
}

// Reader parses the file again only when its time or size changed. The zero value is ready.
type Reader struct {
	path    string
	modTime time.Time
	size    int64
	current Settings
	loaded  bool // a file was read since the path last had none
}

// Read returns the settings at path, the defaults when the file is missing or broken, and whether they differ from the
// previous call's.
func (r *Reader) Read(path string) (Settings, bool) {
	info, err := os.Stat(path)
	if path == "" || err != nil {
		had := r.loaded
		*r = Reader{path: path}

		return Settings{}, had
	}

	if r.path == path && r.modTime.Equal(info.ModTime()) && r.size == info.Size() {
		return r.current, false
	}

	var next Settings

	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &next)
	}

	*r = Reader{path: path, modTime: info.ModTime(), size: info.Size(), current: next, loaded: true}

	return next, true
}
