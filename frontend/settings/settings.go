// Package settings reads pig-crush's own settings file, <agentDir>/pig-crush/settings.json. The crush extension writes
// it (the picker on ctrl+,); a missing file, a missing key or a zero value means the default, which is how pig-crush
// looked before the file existed.
package settings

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
	// QuotaFetch lets the crush extension's quota package ask a provider for its quota; off unless the file turns it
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
	// QuotaChipColour controls warning colours in the help row.
	QuotaChipColour *bool `json:"quotaChipColour,omitempty"`
	// QuotaChipResets shows each window's time to reset in the help row chip; on unless the file turns it off.
	QuotaChipResets *bool `json:"quotaChipResets,omitempty"`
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
	// LiveUsage updates the sidebar's context, speed and cache while a message streams; on unless turned off. Only the
	// crush extension reads it.
	LiveUsage *bool `json:"liveUsage,omitempty"`
	// PinnedModels are the `provider/id` specs the model overlay lists first and Next and Previous Model cycle first.
	PinnedModels []string `json:"pinnedModels,omitempty"`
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
