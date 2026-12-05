package settings

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/8-six/pig-crush/frontend/working"
)

// Kind is how a setting is edited.
type Kind int

// The kinds of setting.
const (
	Bool   Kind = iota // toggles
	Enum               // cycles through Choices
	Number             // steps by Step between Min and Max, or is typed
	Text               // is typed
)

const (
	valueTrue   = "true"
	valueFalse  = "false"
	sidebarAuto = "auto"

	maxGitSeconds = 3600
	fileMode      = 0o600
	dirMode       = 0o755
)

// Spec describes one setting of the file: how it reads, validates and changes.
type Spec struct {
	ID, Label string
	Kind      Kind
	Choices   []string // Enum
	Min, Max  int      // Number
	Step      int      // Number, at least 1
	Unit      string   // Number, shown after the value
	Default   string   // the value the setting has when the file leaves it out
	get       func(Settings) string
	set       func(*Settings, string) // takes a validated value, the default clearing the key
}

// valueError is a value a setting does not accept, worded for the dialog.
type valueError string

func (e valueError) Error() string { return string(e) }

// Value is the setting's value as shown, without the unit.
func (sp Spec) Value(cur Settings) string { return sp.get(cur) }

// Shown is Value with its unit.
func (sp Spec) Shown(cur Settings) string { return sp.get(cur) + sp.Unit }

// IsDefault reports that the setting has its default value.
func (sp Spec) IsDefault(cur Settings) bool { return sp.get(cur) == sp.Default }

// Validate checks value for the setting's kind and returns it in its canonical form.
func (sp Spec) Validate(value string) (string, error) {
	value = strings.TrimSpace(value)

	switch sp.Kind {
	case Bool:
		if value != valueTrue && value != valueFalse {
			return "", valueError(sp.Label + " must be true or false")
		}
	case Enum:
		if !slices.Contains(sp.Choices, value) {
			return "", valueError(sp.Label + " must be one of " + strings.Join(sp.Choices, ", "))
		}
	case Number:
		return sp.validateNumber(value)
	case Text:
		if value == "" {
			return sp.Default, nil
		}
	default:
	}

	return value, nil
}

// Apply validates value and sets it on cur.
func (sp Spec) Apply(cur *Settings, value string) error {
	value, err := sp.Validate(value)
	if err != nil {
		return err
	}

	sp.set(cur, value)

	return nil
}

// Reset gives the setting its default.
func (sp Spec) Reset(cur *Settings) { sp.set(cur, sp.Default) }

// Next is the value dir steps (-1 or 1) from cur: a bool flips, an enum wraps around and a number moves by Step within
// its bounds. A text has no steps and returns its value.
func (sp Spec) Next(cur Settings, dir int) string {
	value := sp.get(cur)

	switch sp.Kind { //nolint:exhaustive // a text has no steps
	case Bool:
		if value == valueTrue {
			return valueFalse
		}

		return valueTrue
	case Enum:
		at := max(slices.Index(sp.Choices, value), 0)

		return sp.Choices[(at+dir+len(sp.Choices))%len(sp.Choices)]
	case Number:
		n, _ := strconv.Atoi(value)

		return strconv.Itoa(min(max(n+dir*max(sp.Step, 1), sp.Min), sp.Max))
	default:
		return value
	}
}

func (sp Spec) validateNumber(value string) (string, error) {
	n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(value, strings.TrimSpace(sp.Unit))))
	if err != nil || n < sp.Min || n > sp.Max {
		return "", valueError(fmt.Sprintf("%s must be a number from %d to %d", sp.Label, sp.Min, sp.Max))
	}

	return strconv.Itoa(n), nil
}

// Specs lists the settings in the order they show.
func Specs() []Spec {
	return append(baseSpecs(), appearanceSpecs()...)
}

func baseSpecs() []Spec {
	return []Spec{
		numberSpec("toolLines", "Tool card lines", " lines", DefaultToolLines, maxLines,
			func(s Settings) int { return s.ToolRows() }, func(s *Settings, n int) { s.ToolLines = n }),
		numberSpec("thinkingLines", "Thinking box lines", " lines", DefaultThinkingLines, maxLines,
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
		numberSpec("toastSeconds", "Notice seconds", "s", DefaultToastSeconds, maxSeconds,
			func(s Settings) int { return int(s.ToastLife().Seconds()) }, func(s *Settings, n int) { s.ToastSeconds = n }),
		numberSpec("gitSeconds", "Git refresh seconds", "s", DefaultGitSeconds, maxGitSeconds,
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
	spec := numberSpec("sidebarWidth", "Sidebar width", " cells", DefaultSidebarWidth, MaxSidebarWidth,
		Settings.SidebarCells, func(s *Settings, n int) { s.SidebarWidth = n })
	spec.Min, spec.Step = MinSidebarWidth, 2

	return spec
}

func numberSpec(id, label, unit string, fallback, ceiling int, get func(Settings) int, set func(*Settings, int)) Spec {
	return Spec{
		ID: id, Label: label, Kind: Number, Min: 1, Max: ceiling, Step: 1, Unit: unit, Default: strconv.Itoa(fallback),
		get: func(s Settings) string { return strconv.Itoa(get(s)) },
		set: func(s *Settings, v string) { set(s, number(v, fallback)) },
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
	n, _ := strconv.Atoi(value)
	if n == fallback {
		return 0
	}

	return n
}

// Write replaces the file whole through a temporary file, so a reader never sees half of it.
func Write(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(path), dirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	tmp := path + ".tmp"

	err = os.WriteFile(tmp, append(data, '\n'), fileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, path)
	if err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}

// Load reads the file at path; a missing or broken file is the defaults.
func Load(path string) Settings {
	var s Settings

	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &s)
	}

	return s
}
