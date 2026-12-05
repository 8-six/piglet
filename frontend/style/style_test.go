package style

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

const themeDir = "coding/extension/host/subprocess/runtime-node/shims/pi-dist/pi-coding-agent/modes/interactive/theme"

// builtin loads a built-in PiG theme with every token it sets, standing in the colour with a placeholder.
func builtin(t *testing.T, name string) *fe.Theme {
	t.Helper()

	root := os.Getenv("PIG_SOURCE_ROOT")
	if root == "" {
		t.Skip("PIG_SOURCE_ROOT is not set")
	}

	//nolint:gosec // the test reads PiG's own source tree
	data, err := os.ReadFile(filepath.Join(root, themeDir, name+".json"))
	if err != nil {
		t.Fatalf("read theme %s: %v", name, err)
	}

	var file struct {
		Colors map[string]json.RawMessage `json:"colors"`
		Export map[string]json.RawMessage `json:"export"`
	}

	err = json.Unmarshal(data, &file)
	if err != nil {
		t.Fatalf("decode theme %s: %v", name, err)
	}

	theme := &fe.Theme{Name: name, Dark: name == "dark", Colors: map[string]string{}}
	for key := range file.Colors {
		theme.Colors[key] = "#808080"
	}

	for key := range file.Export {
		theme.Colors[key] = "#808080"
	}

	return theme
}

func TestEveryTokenResolvesForBuiltinThemes(t *testing.T) {
	for _, name := range []string{"dark", "light"} {
		t.Run(name, func(t *testing.T) {
			palette := Resolve(builtin(t, name))

			for _, token := range Tokens() {
				if palette.Color(token) == "" {
					t.Errorf("token %s (role %s) does not resolve", token, roles[token])
				}
			}
		})
	}
}

func TestResolveWithoutThemeLeavesTerminalColours(t *testing.T) {
	if got := Resolve(nil).Color(Primary); got != "" {
		t.Errorf("primary = %q, want terminal default", got)
	}
}

func TestMarkdownRendersAtWidth(t *testing.T) {
	var markdown Markdown

	theme := builtin(t, "dark")
	src := "# Title\n\nsome **bold** words that need to wrap around the edge\n\n```go\nfunc main() {}\n```\n"

	got, err := markdown.Render(theme, 20, src)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(got, "Title") || !strings.Contains(got, "main") {
		t.Errorf("render lost content: %q", got)
	}

	if strings.HasPrefix(got, "\n") || strings.HasSuffix(got, "\n") {
		t.Errorf("render not trimmed: %q", got)
	}

	again, err := markdown.Render(theme, 20, src)
	if err != nil || again != got {
		t.Errorf("second render differs: err=%v", err)
	}
}

func TestFgHoverShiftsTowardBase(t *testing.T) {
	p := Palette{FgSubtle: "#000000", FgBase: "#646464"}

	if got, want := p.FgHover(FgSubtle, "x"), "\x1b[38;2;35;35;35mx\x1b[39m"; got != want {
		t.Errorf("FgHover = %q, want %q", got, want)
	}

	if got, want := (Palette{FgSubtle: "#000000"}).FgHover(FgSubtle, "x"), p.Fg(FgSubtle, "x"); got != want {
		t.Errorf("without fgBase FgHover = %q, want %q", got, want)
	}
}

func TestFillShowsWithAnEmptyPalette(t *testing.T) {
	palettes := map[string]Palette{
		"system theme": {},
		"dark theme":   {Primary: "#a798d7", OnPrimary: "#101010"},
	}

	for name, palette := range palettes {
		t.Run(name, func(t *testing.T) {
			got := palette.Fill(Primary, OnPrimary, "selected")
			if got == "selected" {
				t.Errorf("Fill left the row plain: %q", got)
			}

			if ansi.Strip(got) != "selected" {
				t.Errorf("Fill changed the text: %q", ansi.Strip(got))
			}
		})
	}

	if got := (Palette{}).Fill(Primary, OnPrimary, ""); got != "" {
		t.Errorf("Fill of nothing = %q", got)
	}
}
