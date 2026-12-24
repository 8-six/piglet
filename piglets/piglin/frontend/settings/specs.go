package settings

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/8-six/piglin/extensions/pig-kit/icon"

	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/working"
)

// quotaSpecs are the settings of the Quota overlay and the live context figures.
func quotaSpecs() []Spec {
	return []Spec{
		numberSpec("quotaWarnAt", "Quota warning threshold", "%", defaultWarnAt, maxPercent, nil, Settings.WarnAt,
			func(s *Settings, n int) { s.QuotaWarnAt = n }),
		numberSpec("quotaCriticalAt", "Quota critical threshold", "%", defaultCriticalAt, maxPercent, nil,
			Settings.CriticalAt, func(s *Settings, n int) { s.QuotaCriticalAt = n }),
		boolSpec("quotaCredits", "Quota: credits and spend", shown("credits"),
			func(s *Settings, v *bool) { s.QuotaCredits = v }),
		boolSpec("quotaModels", "Quota: models", shown("models"), func(s *Settings, v *bool) { s.QuotaModels = v }),
		boolSpec("quotaHistory", "Quota: history", shown("history"), func(s *Settings, v *bool) { s.QuotaHistory = v }),
		boolSpec("quotaAnalytics", "Quota: analytics", shown("analytics"),
			func(s *Settings, v *bool) { s.QuotaAnalytics = v }),
		boolSpec("liveUsage", "Live context figures", Settings.ShowLiveUsage,
			func(s *Settings, v *bool) { s.LiveUsage = v }),
	}
}

// shown reads whether a quota section is shown.
func shown(section string) func(Settings) bool {
	return func(s Settings) bool { return !s.HiddenQuotaSections()[section] }
}

// themeID is the setting of the colours. PiG has one of that name, which this one stands in for.
const themeID = "theme"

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
	themeID: "Auto follows the terminal's background, or a theme you picked in PiG. A terminal with fewer colors gets " +
		"ANSI or mono.",
	"accent":       "The color of focus and links, as #rrggbb. Empty is the theme's own.",
	"reduceMotion": "Stop spinners and other animations.",
	"icons":        "Nerd needs a Nerd Font in the terminal. ASCII is for one without Unicode.",
	"toolLines":    "Maximum visible lines in a tool card.", "thinkingLines": "Maximum visible lines in the thinking box.",
	"gitMarks": "Show Git status marks after the branch.", "helpStatus": "Show extension statuses on the top border.",
	"toastSeconds":     "Time a notice stays, in seconds. A warning stays twice as long, an error until a key.",
	"gitSeconds":       "Interval between Git status refreshes, in seconds.",
	"workingAnimation": "Choose the animation shown while working.",
	"workingLabel":     "Text shown alongside the working animation.",
	"imageBlocks":      "Show images as blocks in chat.", "toolBlocks": "Show compact or full tool blocks.",
	"contextGrid":     "Show context as blocks, compact text, or off.",
	"quotaWarnAt":     "Usage percentage at which the quota chip warns.",
	"quotaCriticalAt": "Usage percentage at which the quota chip is critical.",
	"quotaCredits":    "Show credits and spend in the quota overlay.",
	"quotaModels":     "Show model usage in the quota overlay.",
	"quotaHistory":    "Show usage history in the quota overlay.",
	"quotaAnalytics":  "Show analytics in the quota overlay.",
	"liveUsage":       "Update the context figures while a response streams.",
}

func baseSpecs() []Spec {
	lineSteps := []int{5, 10, 15, 20, 30}

	return []Spec{
		numberSpec("toolLines", "Tool card lines", " lines", DefaultToolLines, maxLines, lineSteps,
			func(s Settings) int { return s.ToolRows() }, func(s *Settings, n int) { s.ToolLines = n }),
		numberSpec("thinkingLines", "Thinking box lines", " lines", DefaultThinkingLines, maxLines, lineSteps,
			func(s Settings) int { return s.ThinkingRows() }, func(s *Settings, n int) { s.ThinkingLines = n }),
		boolSpec("gitMarks", "Git status marks", Settings.ShowGit, func(s *Settings, v *bool) { s.GitMarks = v }),
		boolSpec("helpStatus", "Extension statuses", Settings.ShowStatuses,
			func(s *Settings, v *bool) { s.HelpStatus = v }),
		numberSpec("toastSeconds", "Notice seconds", "s", DefaultToastSeconds, maxSeconds, []int{2, 4, 8, 15, 30},
			func(s Settings) int { return int(s.ToastLife().Seconds()) }, func(s *Settings, n int) { s.ToastSeconds = n }),
		numberSpec("gitSeconds", "Git refresh seconds", "s", DefaultGitSeconds, maxGitSeconds, []int{1, 3, 5, 10, 30},
			func(s Settings) int { return cmp.Or(s.GitSeconds, DefaultGitSeconds) },
			func(s *Settings, n int) { s.GitSeconds = n }),
		{
			ID: "workingAnimation", Label: "Working animation", Kind: Enum, Choices: working.Presets(),
			Default: working.Normalize(""),
			get:     func(s Settings) string { return working.Normalize(s.WorkingAnimation) },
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

// appearanceSpecs are the settings of the chat's look.
func appearanceSpecs() []Spec {
	return []Spec{
		{
			ID: themeID, Label: "Colors", Kind: Enum, Choices: style.Themes(), Default: style.ThemeAuto,
			get: Settings.ThemeName,
			set: func(s *Settings, v string) {
				s.Theme = v
				if v == style.ThemeAuto {
					s.Theme = ""
				}
			},
		},
		{
			ID: "accent", Label: "Accent color", Kind: Text, Unset: "of the theme", check: checkAccent,
			get: func(s Settings) string { return s.Accent },
			set: func(s *Settings, v string) { s.Accent = v },
		},
		{
			ID: "reduceMotion", Label: "Reduce motion", Kind: Bool, Default: valueFalse,
			get: func(s Settings) string { return strconv.FormatBool(s.ReduceMotion) },
			set: func(s *Settings, v string) { s.ReduceMotion = v == valueTrue },
		},
		{
			ID: "icons", Label: "Icons", Kind: Enum, Choices: icon.Sets(), Default: icon.Unicode,
			get: Settings.IconSet,
			set: func(s *Settings, v string) {
				s.Icons = v
				if v == icon.Unicode {
					s.Icons = ""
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

// checkAccent reports a value that is no colour.
func checkAccent(value string) error {
	if !style.IsColor(value) {
		return valueError("Write the color as #rrggbb, such as #7d56f4")
	}

	return nil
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

// DefaultGitSeconds is how often piglin-core looks at the working tree unless told otherwise.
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

// Tab names of the settings dialog; PiG's own settings fall into the first three, piglin's own go in the last.
const (
	TabGeneral = "General"
	TabDisplay = "Display"
	TabImages  = "Images"
	TabPiglin  = "piglin"
)

//nolint:gochecknoglobals // PiG 0.9.5's setting ids by tab; an id that is not listed is General
var tabOf = map[string]string{
	"show-images": TabImages, "image-width-cells": TabImages, "auto-resize-images": TabImages,
	"block-images": TabImages, themeID: TabDisplay, "hide-thinking": TabDisplay, "mermaid-rendering": TabDisplay,
	"show-hardware-cursor": TabDisplay, "clear-on-shrink": TabDisplay, "terminal-progress": TabDisplay,
	"light-theme": TabDisplay, "dark-theme": TabDisplay,
}

// Unused reports a PiG setting that has no effect here, as the frontend draws the editor, the replies and the
// completion list itself.
func Unused(id string) bool {
	return id == "editor-padding" || id == "output-padding" || id == "autocomplete-max-visible"
}

// TabFor is the tab of a PiG setting id.
func TabFor(id string) string {
	if tab, ok := tabOf[id]; ok {
		return tab
	}

	return TabGeneral
}
