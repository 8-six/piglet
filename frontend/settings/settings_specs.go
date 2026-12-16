package settings

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/8-six/pig-crush/frontend/working"
)

// Specs lists the settings in the order they show.
func Specs() []Spec {
	specs := slices.Concat(baseSpecs(), appearanceSpecs(), quotaSpecs())
	for i := range specs {
		specs[i].Help = specHelp[specs[i].ID]
	}

	return specs
}

//nolint:gochecknoglobals // descriptions for the settings table
var specHelp = map[string]string{
	"toolLines":        "Maximum visible lines in a tool card.",
	"thinkingLines":    "Maximum visible lines in the thinking box.",
	"sidebar":          "Show the sidebar automatically or never.",
	"sidebarWidth":     "Width of the sidebar in terminal cells.",
	"gitMarks":         "Show Git status marks in the sidebar.",
	"helpStatus":       "Show status indicators in the help row.",
	"toastSeconds":     "Time notices stay visible, in seconds.",
	"gitSeconds":       "Interval between Git status refreshes, in seconds.",
	"workingAnimation": "Choose the animation shown while working.",
	"workingLabel":     "Text shown alongside the working animation.",
	"sidebarContrast":  "Choose dim or normal sidebar contrast.",
	"usageStyle":       "Show usage as compact text or a card.",
	"imageBlocks":      "Show images as blocks in chat.",
	"toolBlocks":       "Show compact or full tool blocks.",
	"themeSwatches":    "Show colour swatches in the theme picker.",
	"contextGrid":      "Show context as blocks, compact text, or off.",
	"quotaChipColour":  "Colour the quota window nearest its limit.",
	"quotaChipResets":  "Show the time left to each quota window's reset in the help row chip.",
	"quotaWarnAt":      "Usage percentage at which the quota chip warns.",
	"quotaCriticalAt":  "Usage percentage at which the quota chip is critical.",
	"quotaFetch":       "Allow fetching quota from Codex.",
	"quotaOpenRouter":  "Allow fetching quota from OpenRouter.",
	"quotaAnthropic":   "Allow fetching quota from Anthropic.",
	"quotaKimi":        "Allow fetching quota from Kimi Code.",
	"quotaZai":         "Allow fetching quota from Z.ai.",
	"quotaSynthetic":   "Allow fetching quota from Synthetic.",
	"quotaGrok":        "Allow fetching quota from Grok.",
	"quotaOllama":      "Allow fetching quota from Ollama Cloud.",
	"quotaOpenCodeGo":  "Allow fetching quota from OpenCode Go.",
	"quotaCommandCode": "Allow fetching quota from CommandCode.",
	"quotaMinutes":     "Interval between quota refreshes, in minutes.",
	"quotaCredits":     "Show credits and spend in the quota overlay.",
	"quotaModels":      "Show model usage in the quota overlay.",
	"quotaHistory":     "Show usage history in the quota overlay.",
	"quotaAnalytics":   "Show analytics in the quota overlay.",
	"liveUsage":        "Update sidebar usage figures while a response streams.",
}

func baseSpecs() []Spec {
	lineSteps := []int{5, 10, 15, 20, 30}

	return []Spec{
		numberSpec("toolLines", "Tool card lines", " lines", DefaultToolLines, maxLines, lineSteps,
			func(s Settings) int { return s.ToolRows() }, func(s *Settings, n int) { s.ToolLines = n }),
		numberSpec("thinkingLines", "Thinking box lines", " lines", DefaultThinkingLines, maxLines, lineSteps,
			func(s Settings) int { return s.ThinkingRows() }, func(s *Settings, n int) { s.ThinkingLines = n }),
		{
			ID: "sidebar", Label: "Sidebar", Kind: Enum, Choices: []string{sidebarAuto, SidebarNever}, Default: sidebarAuto,
			get: func(s Settings) string {
				if s.SidebarAllowed() {
					return sidebarAuto
				}

				return SidebarNever
			},
			set: func(s *Settings, v string) {
				s.Sidebar = ""
				if v == SidebarNever {
					s.Sidebar = SidebarNever
				}
			},
		},
		sidebarWidthSpec(),
		boolSpec("gitMarks", "Git status marks", Settings.ShowGit, func(s *Settings, v *bool) { s.GitMarks = v }),
		boolSpec("helpStatus", "Statuses in the help row", Settings.ShowStatuses,
			func(s *Settings, v *bool) { s.HelpStatus = v }),
		numberSpec("toastSeconds", "Notice seconds", "s", DefaultToastSeconds, maxSeconds, []int{2, 5, 10, 30},
			func(s Settings) int { return int(s.ToastLife().Seconds()) }, func(s *Settings, n int) { s.ToastSeconds = n }),
		numberSpec("gitSeconds", "Git refresh seconds", "s", DefaultGitSeconds, maxGitSeconds, []int{1, 3, 5, 10, 30},
			func(s Settings) int { return cmp.Or(s.GitSeconds, DefaultGitSeconds) },
			func(s *Settings, n int) { s.GitSeconds = n }),
		{
			ID: "workingAnimation", Label: "Working animation", Kind: Enum, Choices: working.Presets(),
			Default: working.Normalize(""),
			get:     func(s Settings) string { return s.Animation() },
			set: func(s *Settings, v string) {
				s.WorkingAnimation = v
				if v == working.Normalize("") {
					s.WorkingAnimation = ""
				}
			},
		},
		{
			ID: "workingLabel", Label: "Working label", Kind: Text, Default: working.DefaultLabel,
			get: func(s Settings) string { return s.Label() },
			set: func(s *Settings, v string) {
				s.WorkingLabel = v
				if v == working.DefaultLabel {
					s.WorkingLabel = ""
				}
			},
		},
	}
}

// appearanceSpecs are the settings of the sidebar look.
func appearanceSpecs() []Spec {
	return []Spec{
		{
			ID: "sidebarContrast", Label: "Sidebar contrast", Kind: Enum, Choices: []string{ContrastDim, ContrastNormal},
			Default: ContrastDim,
			get:     Settings.Contrast,
			set: func(s *Settings, v string) {
				s.SidebarContrast = ""
				if v == ContrastNormal {
					s.SidebarContrast = v
				}
			},
		},
		{
			ID: "usageStyle", Label: "Usage style", Kind: Enum, Choices: []string{UsageCompact, UsageCard},
			Default: UsageCompact,
			get:     Settings.Usage,
			set: func(s *Settings, v string) {
				s.UsageStyle = ""
				if v == UsageCard {
					s.UsageStyle = v
				}
			},
		},
		boolSpec("imageBlocks", "Image blocks", Settings.ImageChips, func(s *Settings, v *bool) { s.ImageBlocks = v }),
		{
			ID: "toolBlocks", Label: "Tool blocks", Kind: Enum, Choices: []string{BlocksCompact, BlocksFull},
			Default: BlocksCompact,
			get:     Settings.Blocks,
			set: func(s *Settings, v string) {
				s.ToolBlocks = ""
				if v == BlocksFull {
					s.ToolBlocks = v
				}
			},
		},
		boolSpec("themeSwatches", "Theme swatches", Settings.ShowSwatches,
			func(s *Settings, v *bool) { s.ThemeSwatches = v }),
		{
			ID: "contextGrid", Label: "Context grid", Kind: Enum, Choices: []string{GridBlocks, GridCompact, GridOff},
			Default: GridBlocks,
			get:     Settings.Grid,
			set: func(s *Settings, v string) {
				s.ContextGrid = ""
				if v != GridBlocks {
					s.ContextGrid = v
				}
			},
		},
	}
}

func sidebarWidthSpec() Spec {
	spec := numberSpec("sidebarWidth", "Sidebar width", " cells", DefaultSidebarWidth, MaxSidebarWidth, nil,
		Settings.SidebarCells, func(s *Settings, n int) { s.SidebarWidth = n })
	spec.Min, spec.Step = MinSidebarWidth, 2

	return spec
}

func numberSpec(
	id, label, unit string, fallback, ceiling int, steps []int, get func(Settings) int, set func(*Settings, int),
) Spec {
	return Spec{
		ID: id, Label: label, Kind: Number, Min: 1, Max: ceiling, Step: 1, Steps: steps, Unit: unit,
		Default: strconv.Itoa(fallback),
		get:     func(s Settings) string { return strconv.Itoa(get(s)) },
		set:     func(s *Settings, v string) { set(s, number(v, fallback)) },
	}
}

// DefaultGitSeconds is how often the crush extension looks at the working tree unless told otherwise.
const DefaultGitSeconds = 3

func boolSpec(id, label string, get func(Settings) bool, set func(*Settings, *bool)) Spec {
	return Spec{
		ID: id, Label: label, Kind: Bool, Default: valueTrue,
		get: func(s Settings) string { return strconv.FormatBool(get(s)) },
		set: func(s *Settings, v string) {
			if v == valueTrue {
				set(s, nil)

				return
			}

			off := false
			set(s, &off)
		},
	}
}

// number is value as the file stores it: zero, which omits the key, for the default.
func number(value string, fallback int) int {
	n, _ := strconv.Atoi(value) // a malformed count stays 0
	if n == fallback {
		return 0
	}

	return n
}
