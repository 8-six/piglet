package frontend

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/chat"
	"github.com/8-six/piglin/frontend/ctxwindow"
	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/quota"
	"github.com/8-six/piglin/frontend/style"
)

var updateGolden = flag.Bool("update", false, "rewrite golden files") //nolint:gochecknoglobals // test flag

type goldenVariant struct {
	name  string
	theme *fe.Theme
	width int
	rows  int
	plain bool
	icons string
}

const (
	darkTheme   = "dark"
	lightTheme  = "light"
	fauxModel   = "faux-1"
	testFile    = "main.go"
	defaultNote = "Theme picks dark, light or automatic."
)

// colors are the page's colours of a variant.
func (v goldenVariant) colors() style.Palette { return v.set().Page }

// raised are the colours of its dialogs.
func (v goldenVariant) raised() style.Palette { return v.set().Raised }

func (v goldenVariant) set() style.Set {
	if v.plain {
		return style.Resolve(style.Request{Theme: style.ThemeMono, Profile: colorprofile.ASCII})
	}

	background := "#ffffff"
	if v.theme.Dark {
		background = "#17181a"
	}

	return style.Resolve(style.Request{Background: background, PiG: v.theme, Profile: colorprofile.TrueColor})
}

func goldenVariants() []goldenVariant {
	return []goldenVariant{
		{"dark-120x40", &fe.Theme{Name: darkTheme, Dark: true}, 120, 40, false, icon.Unicode},
		{"dark-210x56", &fe.Theme{Name: darkTheme, Dark: true}, 210, 56, false, icon.Unicode},
		{"light-120x40", &fe.Theme{Name: lightTheme, Dark: false}, 120, 40, false, icon.Unicode},
		{"dark-80x24", &fe.Theme{Name: darkTheme, Dark: true}, 80, 24, false, icon.Unicode},
		{"dark-40x24", &fe.Theme{Name: darkTheme, Dark: true}, 40, 24, false, icon.Unicode},
		{"nocolor-120x40", nil, 120, 40, true, icon.Unicode},
		{"nerd-120x40", &fe.Theme{Name: darkTheme, Dark: true}, 120, 40, false, icon.Nerd},
		{"ascii-80x24", &fe.Theme{Name: darkTheme, Dark: true}, 80, 24, false, icon.ASCII},
	}
}

// TestScreens_MatchTheGoldens locks representative chat, dialog, settings, context and quota renders at the
// canonical sizes and colour modes.
//
//nolint:gocognit // test table of screen builders
func TestScreens_MatchTheGoldens(t *testing.T) {
	t.Cleanup(func() { icon.Use(icon.Unicode) })

	screens := map[string]func(goldenVariant) []string{
		"chat": func(v goldenVariant) []string {
			var c chat.Chat

			pal := v.colors()
			c.SetColors(pal, style.NewAdopter(v.theme, pal))

			c.Apply(fe.Op{ID: "u", Kind: fe.Insert, Node: fe.MarkdownText{Role: fe.RoleUser, Text: "Show me main.go"}})
			c.Apply(fe.Op{ID: "a", Kind: fe.Insert, Index: 1, Node: fe.MarkdownText{
				Role: fe.RoleAssistant, Text: "Here is the file:\n\n```go\npackage main\n```",
			}})
			c.SetFooter(fe.Footer{Model: fauxModel, Provider: "test-faux"})

			return c.Render(layout.Compute(v.width, v.rows, 0).Chat.W, 16)
		},
		"tool-cards": func(v goldenVariant) []string {
			var c chat.Chat

			pal := v.colors()
			c.SetColors(pal, style.NewAdopter(v.theme, pal))

			c.Apply(fe.Op{ID: "r", Kind: fe.Insert, Node: fe.ToolCard{
				Name: "read", Status: fe.ToolDone, Arguments: map[string]any{"path": "main.go"},
				Output: "package main\n\nfunc main() {}\n",
			}})
			c.Apply(fe.Op{ID: "e", Kind: fe.Insert, Index: 1, Node: fe.ToolCard{
				Name: "bash", Status: fe.ToolError, Arguments: map[string]any{"command": "false"}, Output: "failed",
			}})

			return c.Render(layout.Compute(v.width, v.rows, 0).Chat.W, 12)
		},
		"commands": func(v goldenVariant) []string {
			var m dialog.Modal

			pal := v.raised()
			block := m.Choose(pal, "commands", dialog.Choice{
				Title: "Commands", Selected: 1, Hints: []dialog.Hint{dialog.HintChoose, dialog.HintClose},
				Rows: []dialog.Row{{Title: "model", Info: "switch model"}, {Title: "settings", Info: "open settings"}},
			}, dialog.Area{X: 0, W: v.width - 2, Rows: v.rows})

			return block.Lines
		},
		"settings": func(v goldenVariant) []string {
			var m dialog.Modal

			pal := v.raised()
			block := m.Tabs(pal, "settings", dialog.Tabs{
				Title: "Settings", Names: []string{"Display", "Pruning"}, Current: 0, Selected: 0,
				Rows: []dialog.Row{{Title: "Theme", Info: darkTheme}, {Title: "Toast", Info: "3 s"}},
				Note: defaultNote, Hints: []dialog.Hint{
					dialog.HintChoose,
					{Key: "tab/shift+tab", Desc: "tabs"},
					{Key: style.ArrowLeft + "/" + style.Arrow, Desc: "change"},
					dialog.HintClose,
				},
			}, dialog.Area{X: 0, W: v.width - 2, Rows: v.rows})

			return block.Lines
		},
		"context": func(v goldenVariant) []string {
			var view ctxwindow.View

			pal := v.raised()
			view.Data = ctxwindow.Data{
				Model: fauxModel, Window: 128000, Used: 12000,
				Categories: []ctxwindow.Category{{ID: "user", Label: "User messages", Tokens: 12000}},
			}
			view.Open()

			return view.Render(pal, dialog.Area{X: 0, W: v.width - 2, Rows: v.rows}, -1).Lines
		},
		"quota": func(v goldenVariant) []string {
			var view quota.View

			pal := v.raised()
			view.Data = quota.Data{
				Provider: "test-faux", Plan: "Pro", UpdatedAt: 1,
				Windows: []quota.Window{{ID: "5h", Label: "5h", Used: 23, Seconds: 18000}},
			}
			view.Now = time.Unix(1_700_000_000, 0)
			view.Open()

			return view.Render(pal, dialog.Area{X: 0, W: v.width - 2, Rows: v.rows}, -1).Lines
		},
	}

	dir := filepath.Join("testdata", "golden")
	if *updateGolden {
		err := os.MkdirAll(dir, 0o750)
		if err != nil {
			t.Fatal(err)
		}
	}

	for name, render := range screens {
		for _, v := range goldenVariants() {
			icon.Use(v.icons)

			lines := render(v)
			for _, line := range lines {
				if w := ansi.StringWidth(line); w > v.width {
					t.Errorf("%s/%s line overflows: %d > %d: %q", name, v.name, w, v.width, ansi.Strip(line))
				}
			}

			got := strings.Join(lines, "\n") + "\n"
			path := filepath.Join(dir, name+"-"+v.name+".golden")

			if *updateGolden {
				err := os.WriteFile(path, []byte(got), 0o600)
				if err != nil {
					t.Fatal(err)
				}

				continue
			}

			want, err := os.ReadFile(path) //nolint:gosec // test data under testdata
			if err != nil {
				t.Fatalf("read %s: %v (run go test -run Golden -update)", path, err)
			}

			if got != string(want) {
				t.Errorf("%s golden mismatch; run go test -run Golden -update", path)
			}
		}
	}
}
