package frontend

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/chat"
	"github.com/8-six/truffle/frontend/ctxwindow"
	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/quota"
	"github.com/8-six/truffle/frontend/sidebar"
	"github.com/8-six/truffle/frontend/style"
)

var updateGolden = flag.Bool("update", false, "rewrite golden files") //nolint:gochecknoglobals // test flag

type goldenVariant struct {
	name  string
	theme *fe.Theme
	width int
	rows  int
	plain bool
}

const (
	darkTheme   = "dark"
	lightTheme  = "light"
	fauxModel   = "faux-1"
	testFile    = "main.go"
	defaultNote = "Theme picks dark, light or automatic."
)

func goldenVariants() []goldenVariant {
	return []goldenVariant{
		{"dark-120x40", &fe.Theme{Name: darkTheme, Dark: true}, 120, 40, false},
		{"light-120x40", &fe.Theme{Name: lightTheme, Dark: false}, 120, 40, false},
		{"dark-80x24", &fe.Theme{Name: darkTheme, Dark: true}, 80, 24, false},
		{"dark-40x24", &fe.Theme{Name: darkTheme, Dark: true}, 40, 24, false},
		{"nocolor-120x40", nil, 120, 40, true},
	}
}

// TestGoldenScreens locks representative chat, dialog, settings, sidebar, context and quota renders at the four
// canonical sizes and colour modes.
//
//nolint:gocognit,cyclop,funlen // test table of screen builders
func TestGoldenScreens(t *testing.T) {
	screens := map[string]func(goldenVariant) []string{
		"chat": func(v goldenVariant) []string {
			var c chat.Chat
			if !v.plain {
				c.SetTheme(v.theme)
			}

			c.Apply(fe.Op{ID: "u", Kind: fe.Insert, Node: fe.MarkdownText{Role: fe.RoleUser, Text: "Show me main.go"}})
			c.Apply(fe.Op{ID: "a", Kind: fe.Insert, Index: 1, Node: fe.MarkdownText{
				Role: fe.RoleAssistant, Text: "Here is the file:\n\n```go\npackage main\n```",
			}})
			c.SetFooter(fe.Footer{Model: fauxModel, Provider: "test-faux"})

			return c.Render(min(v.width-2, 96), 16)
		},
		"tool-cards": func(v goldenVariant) []string {
			var c chat.Chat
			if !v.plain {
				c.SetTheme(v.theme)
			}

			c.Apply(fe.Op{ID: "r", Kind: fe.Insert, Node: fe.ToolCard{
				Name: "read", Status: fe.ToolDone, Arguments: map[string]any{"path": "main.go"},
				Output: "package main\n\nfunc main() {}\n",
			}})
			c.Apply(fe.Op{ID: "e", Kind: fe.Insert, Index: 1, Node: fe.ToolCard{
				Name: "bash", Status: fe.ToolError, Arguments: map[string]any{"command": "false"}, Output: "failed",
			}})

			return c.Render(min(v.width-2, 96), 12)
		},
		"commands": func(v goldenVariant) []string {
			var m dialog.Modal

			pal := style.Resolve(v.theme)
			block := m.Choose(pal, "commands", dialog.Choice{
				Title: "Commands", Selected: 1, Hints: []dialog.Hint{dialog.HintChoose, dialog.HintClose},
				Rows: []dialog.Row{{Title: "model", Info: "switch model"}, {Title: "settings", Info: "open settings"}},
			}, dialog.Area{X: 0, W: min(v.width, 100), Rows: v.rows})

			return block.Lines
		},
		"settings": func(v goldenVariant) []string {
			var m dialog.Modal

			pal := style.Resolve(v.theme)
			block := m.Tabs(pal, "settings", dialog.Tabs{
				Title: "Settings", Names: []string{"Display", "Pruning"}, Current: 0, Selected: 0,
				Rows: []dialog.Row{{Title: "Theme", Info: darkTheme}, {Title: "Toast", Info: "3 s"}},
				Note: defaultNote, Hints: []dialog.Hint{
					dialog.HintChoose,
					{Key: "tab/shift+tab", Desc: "tabs"},
					{Key: style.ArrowLeft + "/" + style.Arrow, Desc: "change"},
					dialog.HintClose,
				},
			}, dialog.Area{X: 0, W: min(v.width, 100), Rows: v.rows})

			return block.Lines
		},
		"sidebar": func(v goldenVariant) []string {
			var s sidebar.Sidebar

			pal := style.Resolve(v.theme)
			in := sidebar.Input{
				Footer: fe.Footer{
					Cwd: "/tmp/project", Model: fauxModel, GitBranch: "main",
					ContextUsage: fe.ContextUsage{Tokens: 12000, Percent: 9.3, ContextWindow: 128000},
				},
				Now: time.Unix(1_700_000_000, 0),
			}

			return s.Render(pal, in, 38, 26)
		},
		"context": func(v goldenVariant) []string {
			var view ctxwindow.View

			pal := style.Resolve(v.theme)
			view.Data = ctxwindow.Data{
				Model: fauxModel, Window: 128000, Used: 12000,
				Categories: []ctxwindow.Category{{ID: "user", Label: "User messages", Tokens: 12000}},
			}
			view.Open()

			return view.Render(pal, dialog.Area{X: 0, W: min(v.width, 100), Rows: v.rows}, -1).Lines
		},
		"composer": func(v goldenVariant) []string {
			pal := style.Resolve(v.theme)
			r := layout.Rect{W: min(v.width-2, layout.ComposerMaxWidth), H: layout.EditorRows + 2}

			return layout.Composer(pal, r, []string{"main /tmp/project", "9%"})
		},
		"quota": func(v goldenVariant) []string {
			var view quota.View

			pal := style.Resolve(v.theme)
			view.Data = quota.Data{
				Provider: "test-faux", Plan: "Pro", UpdatedAt: 1,
				Windows: []quota.Window{{ID: "5h", Label: "5h", Used: 23, Seconds: 18000}},
			}
			view.Now = time.Unix(1_700_000_000, 0)
			view.Open()

			return view.Render(pal, dialog.Area{X: 0, W: min(v.width, 100), Rows: v.rows}, -1).Lines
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
