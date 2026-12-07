package crush

import (
	"cmp"
	"slices"
	"strconv"
)

const (
	defaultLines        = 10
	defaultSidebarWidth = 40
	defaultToast        = 5
	defaultGit          = 3
	sidebarAuto         = "auto"
	sidebarNever        = "never"
	boolOn              = "on"
	boolOff             = "off"
	styleCompact        = "compact"
)

//nolint:gochecknoglobals // the values a setting cycles through
var (
	lineChoices  = []int{5, 10, 15, 20, 30}
	toastChoices = []int{2, 5, 10, 30}
	gitChoices   = []int{1, 3, 5, 10, 30}
	widthChoices = []int{24, 28, 32, 36, 40, 44, 50, 60}

	// animationChoices are frontend/working's presets, shimmer (the default) first.
	animationChoices = []string{"shimmer", "waves", "dna", "cylon", "snake", "dots", "pulse", "none"}
)

// setting is one row of the settings picker: how it reads and how it steps to its next value.
type setting struct {
	label string
	show  func(settingsFile) string
	next  func(*settingsFile)
}

func onOff(value *bool) string {
	if value == nil || *value {
		return boolOn
	}

	return boolOff
}

func toggle(value **bool) {
	flipped := onOff(*value) == boolOff
	*value = &flipped
}

// step is the choice after current in choices; a value that is not a choice goes to the first one.
func step(current, fallback int, choices []int) int {
	if current <= 0 {
		current = fallback
	}

	i := slices.Index(choices, current)

	return choices[(i+1)%len(choices)]
}

// nextChoice is the choice after current; an unknown value, which reads as the first choice, goes to the second.
func nextChoice(current string, choices []string) string {
	i := max(slices.Index(choices, current), 0)

	return choices[(i+1)%len(choices)]
}

func orDefault(value, fallback int) string {
	if value <= 0 {
		value = fallback
	}

	return strconv.Itoa(value)
}

//nolint:gochecknoglobals // the settings table
var settingRows = []setting{
	{
		"Tool card lines", func(s settingsFile) string { return orDefault(s.ToolLines, defaultLines) },
		func(s *settingsFile) { s.ToolLines = step(s.ToolLines, defaultLines, lineChoices) },
	},
	{
		"Thinking box lines", func(s settingsFile) string { return orDefault(s.ThinkingLines, defaultLines) },
		func(s *settingsFile) { s.ThinkingLines = step(s.ThinkingLines, defaultLines, lineChoices) },
	},
	{
		"Sidebar", func(s settingsFile) string {
			if s.Sidebar == sidebarNever {
				return sidebarNever
			}

			return sidebarAuto
		},
		func(s *settingsFile) {
			if s.Sidebar == sidebarNever {
				s.Sidebar = sidebarAuto
			} else {
				s.Sidebar = sidebarNever
			}
		},
	},
	{
		"Sidebar width", func(s settingsFile) string { return orDefault(s.SidebarWidth, defaultSidebarWidth) },
		func(s *settingsFile) { s.SidebarWidth = step(s.SidebarWidth, defaultSidebarWidth, widthChoices) },
	},
	{
		"Git status marks", func(s settingsFile) string { return onOff(s.GitMarks) },
		func(s *settingsFile) { toggle(&s.GitMarks) },
	},
	{
		"Statuses in the help row", func(s settingsFile) string { return onOff(s.HelpStatus) },
		func(s *settingsFile) { toggle(&s.HelpStatus) },
	},
	{
		"Notice seconds", func(s settingsFile) string { return orDefault(s.ToastSeconds, defaultToast) },
		func(s *settingsFile) { s.ToastSeconds = step(s.ToastSeconds, defaultToast, toastChoices) },
	},
	{
		"Working animation", func(s settingsFile) string { return cmp.Or(s.WorkingAnimation, animationChoices[0]) },
		func(s *settingsFile) { s.WorkingAnimation = nextChoice(s.WorkingAnimation, animationChoices) },
	},
	{
		"Git refresh seconds", func(s settingsFile) string { return orDefault(s.GitSeconds, defaultGit) },
		func(s *settingsFile) { s.GitSeconds = step(s.GitSeconds, defaultGit, gitChoices) },
	},
	{
		"Sidebar contrast", func(s settingsFile) string { return cmp.Or(s.SidebarContrast, "dim") },
		func(s *settingsFile) {
			s.SidebarContrast = nextChoice(cmp.Or(s.SidebarContrast, "dim"), []string{"dim", "normal"})
		},
	},
	{
		"Usage style", func(s settingsFile) string { return cmp.Or(s.UsageStyle, styleCompact) },
		func(s *settingsFile) {
			s.UsageStyle = nextChoice(cmp.Or(s.UsageStyle, styleCompact), []string{styleCompact, "card"})
		},
	},
	{
		"Image blocks", func(s settingsFile) string { return onOff(s.ImageBlocks) },
		func(s *settingsFile) { toggle(&s.ImageBlocks) },
	},
	{
		"Tool blocks", func(s settingsFile) string { return cmp.Or(s.ToolBlocks, styleCompact) },
		func(s *settingsFile) {
			s.ToolBlocks = nextChoice(cmp.Or(s.ToolBlocks, styleCompact), []string{styleCompact, "full"})
		},
	},
	{
		"Theme swatches", func(s settingsFile) string { return onOff(s.ThemeSwatches) },
		func(s *settingsFile) { toggle(&s.ThemeSwatches) },
	},
	{
		"Context grid", func(s settingsFile) string { return cmp.Or(s.ContextGrid, "blocks") },
		func(s *settingsFile) {
			s.ContextGrid = nextChoice(cmp.Or(s.ContextGrid, "blocks"), []string{"blocks", styleCompact, boolOff})
		},
	},
}

// settingLabels are the picker's rows: the name and the value now.
func settingLabels(s settingsFile) []string {
	labels := make([]string, 0, len(settingRows))
	for _, row := range settingRows {
		labels = append(labels, row.label+": "+row.show(s))
	}

	return labels
}
