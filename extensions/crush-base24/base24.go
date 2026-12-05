// Package base24 is the crush-base24 extension of pig-crush: it turns every Base24 scheme of tinted-theming into a PiG
// theme (all the roles the frontend paints with) and hands the theme files to PiG on resources_discover.
//
// Mapping, base24 slot to Crush role to PiG tokens (see roles). Primary is base0E, the purple/accent slot of the spec;
// secondary (PiG's border) is base0D. Foregrounds and accents that would read below 3:1 on base00 are moved toward
// base05 until they do (ensure), so no scheme gives unreadable muted text.
package base24

import (
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
	"gopkg.in/yaml.v3"
)

//go:embed schemes/base24/*.yaml
var schemes embed.FS

// Prefix starts the id of every theme this extension registers.
const Prefix = "base24-"

const (
	subtleRatio   = 3.02  // readable muted text, with a margin over 3:1
	accentRatio   = 3.02  // readable accents and status colours
	textRatio     = 7.0   // base05 on base00
	selectRatio   = 4.5   // fgBase on the selection
	poleLuminance = 0.179 // background luminance at which black and white read equally well
	darkLimit     = 0.4   // base00 luminance below which a scheme without a variant counts as dark

	dirMode  = 0o755
	fileMode = 0o644

	indexFile = "index.json"

	washShare      = 0.2  // how much of a status colour tints a card background
	highlightShare = 0.3  // the same for a search match
	cardLift       = 0.06 // how far base00 moves toward the text for a card that base01 would not set apart
	cardMinimum    = 1.03 // contrast below which base01 does not set a card apart from base00
	halfway        = 0.5

	applyTries = 50
	applyWait  = 100 * time.Millisecond
)

// Theme is one scheme as a PiG theme.
type Theme struct {
	ID     string
	Name   string
	Author string
	Dark   bool
	Colors map[string]string
	Export map[string]string
	// Swatch is base08 to base0F as "#rrggbb".
	Swatch []string
}

// Entry is what the index file says about a theme: what the frontend shows in the theme picker.
type Entry struct {
	Name   string   `json:"name"`
	Author string   `json:"author"`
	Dark   bool     `json:"dark"`
	Swatch []string `json:"swatch"`
}

// scheme is the YAML of a Base24 scheme.
type scheme struct {
	Name    string            `yaml:"name"`
	Author  string            `yaml:"author"`
	Variant string            `yaml:"variant"`
	Palette map[string]string `yaml:"palette"`
}

// colours holds the colours the roles are built from.
type colours struct {
	slot                                        map[string]rgb
	bg, fg                                      rgb
	fgSubtle, fgMoreSubtle, fgMostSubtle        rgb
	primary, secondary                          rgb
	bgLeast, bgLess, bgMost, separator          rgb
	success, successMore, error, errorMore      rgb
	warning, info, infoMore, number, thinkingHi rgb
}

// role is one Crush colour: the colour it takes and the PiG tokens that carry it.
type role struct {
	crush  string
	colour func(colours) rgb
	tokens []string
	export bool // the tokens live under export
}

func tint(share float64, accent func(colours) rgb) func(colours) rgb {
	return func(c colours) rgb { return mix(c.bg, accent(c), share) }
}

// roles is the one mapping table of the extension: Crush role, base24 source, PiG tokens.
//
//nolint:gochecknoglobals,lll // the one mapping table
var roles = []role{
	{"fgBase", func(c colours) rgb { return c.fg }, []string{"text", "userMessageText", "toolTitle", "searchMatchText", "mdCodeBlock"}, false},
	{"fgSubtle", func(c colours) rgb { return c.fgSubtle }, []string{
		"muted", "thinkingText", "toolOutput", "mdLinkUrl", "mdCodeBlockBorder", "mdQuote", "mdQuoteBorder", "mdHr",
		"toolDiffContext", "syntaxComment", "syntaxPunctuation", "scrollbarThumb", "customMessageText", "thinkingMinimal",
	}, false},
	{"fgMoreSubtle", func(c colours) rgb { return c.fgMoreSubtle }, []string{"dim"}, false},
	{"fgMostSubtle", func(c colours) rgb { return c.fgMostSubtle }, []string{"thinkingOff"}, false},
	{"primary", func(c colours) rgb { return c.primary }, []string{
		"accent", "borderAccent", "mdHeading", "mdCode", "mdListBullet", "customMessageLabel", "syntaxKeyword",
	}, false},
	{"brightPurple", func(c colours) rgb { return c.thinkingHi }, []string{"thinkingHigh"}, false},
	{"secondary", func(c colours) rgb { return c.secondary }, []string{"border", "syntaxFunction", "thinkingMedium"}, false},
	{"separator", func(c colours) rgb { return c.separator }, []string{"borderMuted"}, false},
	{"bgBase", func(c colours) rgb { return c.bg }, []string{"pageBg"}, true},
	{"bgLeastVisible", func(c colours) rgb { return c.bgLeast }, []string{"cardBg"}, true},
	{"bgLeastVisible", func(c colours) rgb { return c.bgLeast }, []string{"customMessageBg"}, false},
	{"bgLessVisible", func(c colours) rgb { return c.bgLess }, []string{"toolPendingBg", "userMessageBg", "scrollbarTrack"}, false},
	{"bgMostVisible", func(c colours) rgb { return c.bgMost }, []string{"selectedBg"}, false},
	{"success", func(c colours) rgb { return c.success }, []string{"success", "bashMode", "syntaxString"}, false},
	{"successMoreSubtle", func(c colours) rgb { return c.successMore }, []string{"toolDiffAdded"}, false},
	{"successMostSubtle", tint(washShare, func(c colours) rgb { return c.success }), []string{"toolSuccessBg"}, false},
	{"error", func(c colours) rgb { return c.error }, []string{"error", "syntaxVariable"}, false},
	{"destructiveMoreSubtle", func(c colours) rgb { return c.errorMore }, []string{"toolDiffRemoved", "thinkingXhigh"}, false},
	{"destructiveSubtle", tint(washShare, func(c colours) rgb { return c.error }), []string{"toolErrorBg"}, false},
	{"warning", func(c colours) rgb { return c.warning }, []string{"warning", "syntaxType"}, false},
	{"warningSubtle", tint(highlightShare, func(c colours) rgb { return c.warning }), []string{"searchMatchBg"}, false},
	{"info", func(c colours) rgb { return c.info }, []string{"mdLink", "syntaxOperator"}, false},
	{"infoMoreSubtle", func(c colours) rgb { return c.infoMore }, []string{"thinkingLow"}, false},
	{"infoMostSubtle", tint(washShare, func(c colours) rgb { return c.info }), []string{"infoBg"}, true},
	{"number", func(c colours) rgb { return c.number }, []string{"syntaxNumber", "thinkingMax"}, false},
}

// slots lists base00 to base17 in spec order.
//
//nolint:gochecknoglobals // the spec's slot names
var slots = []string{
	"base00", "base01", "base02", "base03", "base04", "base05", "base06", "base07", "base08", "base09", "base0A",
	"base0B", "base0C", "base0D", "base0E", "base0F", "base10", "base11", "base12", "base13", "base14", "base15",
	"base16", "base17",
}

// buildColours derives the colours of the roles from a scheme's palette.
func buildColours(slot map[string]rgb) colours {
	bg := slot["base00"]

	// Some schemes (terminal palettes above all) leave base05 too close to base00; their text moves toward black or
	// white, whichever reads better, and so does everything ensure raises below.
	pole := rgb{1, 1, 1}
	if bg.luminance() > poleLuminance {
		pole = rgb{}
	}

	fg := ensure(slot["base05"], bg, pole, textRatio)

	// Same-as-page card backgrounds would hide code blocks, so a scheme whose base01 equals base00 gets a faint lift.
	least := slot["base01"]
	if contrast(least, bg) < cardMinimum {
		least = mix(bg, fg, cardLift)
	}

	most := slot["base03"]
	if contrast(fg, most) < selectRatio {
		most = slot["base02"]
	}

	subtle := ensure(slot["base04"], bg, pole, subtleRatio)

	accent := func(name string) rgb { return ensure(slot[name], bg, pole, accentRatio) }

	return colours{
		slot: slot, bg: bg, fg: fg,
		fgSubtle:     subtle,
		fgMoreSubtle: ensure(mix(slot["base04"], slot["base03"], halfway), bg, pole, subtleRatio),
		fgMostSubtle: slot["base03"],
		primary:      accent("base0E"), secondary: accent("base0D"),
		bgLeast: least, bgLess: slot["base02"], bgMost: most, separator: slot["base03"],
		success: accent("base0B"), successMore: accent("base14"),
		error: accent("base08"), errorMore: accent("base12"),
		warning: accent("base0A"), info: accent("base0C"), infoMore: accent("base15"),
		number: accent("base09"), thinkingHi: accent("base17"),
	}
}

// build turns a scheme into a theme.
func build(stem string, raw scheme) (Theme, error) {
	slot := make(map[string]rgb, len(slots))

	for _, name := range slots {
		value, err := parseHex(raw.Palette[name])
		if err != nil {
			return Theme{}, fmt.Errorf("%s: %w", name, err)
		}

		slot[name] = value
	}

	c := buildColours(slot)
	theme := Theme{
		ID: Prefix + stem, Name: cmp.Or(raw.Name, stem), Author: raw.Author,
		Dark:   raw.Variant == "dark" || (raw.Variant != "light" && c.bg.luminance() < darkLimit),
		Colors: map[string]string{}, Export: map[string]string{},
	}

	for _, r := range roles {
		target := theme.Colors
		if r.export {
			target = theme.Export
		}

		for _, token := range r.tokens {
			target[token] = r.colour(c).hex()
		}
	}

	for _, name := range slots[8:16] {
		theme.Swatch = append(theme.Swatch, slot[name].hex())
	}

	return theme, nil
}

// Themes parses every embedded scheme, sorted by name. A scheme that does not parse is skipped and reported.
func Themes() ([]Theme, []error) {
	files, err := schemes.ReadDir("schemes/base24")
	if err != nil {
		return nil, []error{fmt.Errorf("read embedded schemes: %w", err)}
	}

	var (
		themes []Theme
		errs   []error
	)

	for _, file := range files {
		stem := strings.TrimSuffix(file.Name(), path.Ext(file.Name()))

		data, err := schemes.ReadFile("schemes/base24/" + file.Name())
		if err != nil {
			errs = append(errs, fmt.Errorf("read scheme %s: %w", stem, err))

			continue
		}

		var raw scheme

		err = yaml.Unmarshal(data, &raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("parse scheme %s: %w", stem, err))

			continue
		}

		theme, err := build(stem, raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("scheme %s: %w", stem, err))

			continue
		}

		themes = append(themes, theme)
	}

	slices.SortFunc(themes, func(a, b Theme) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})

	return themes, errs
}

// Dir is where the theme files and the index are written: <agentDir>/pig-crush/themes, which both this extension and
// the frontend can find without talking to each other.
func Dir(agentDir string) string {
	return filepath.Join(agentDir, "pig-crush", "themes")
}

// file is the theme as PiG's theme format wants it.
type file struct {
	Name       string            `json:"name"`
	Appearance string            `json:"appearance"`
	Colors     map[string]string `json:"colors"`
	Export     map[string]string `json:"export"`
}

// Write puts one JSON file per theme and the index into dir, touching only files whose content changed, and returns
// the theme file paths in picker order.
func Write(dir string, themes []Theme) ([]string, error) {
	err := os.MkdirAll(dir, dirMode) //nolint:gosec // the extension's own directory
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", dir, err)
	}

	paths := make([]string, 0, len(themes))
	index := make(map[string]Entry, len(themes))

	for _, theme := range themes {
		appearance := "light"
		if theme.Dark {
			appearance = "dark"
		}

		data, err := json.MarshalIndent(file{theme.ID, appearance, theme.Colors, theme.Export}, "", "\t")
		if err != nil {
			return nil, fmt.Errorf("encode theme %s: %w", theme.ID, err)
		}

		target := filepath.Join(dir, theme.ID+".json")

		err = writeIfChanged(target, data)
		if err != nil {
			return nil, err
		}

		paths = append(paths, target)
		index[theme.ID] = Entry{Name: theme.Name, Author: shortAuthor(theme.Author), Dark: theme.Dark, Swatch: theme.Swatch}
	}

	data, err := json.Marshal(index)
	if err != nil {
		return nil, fmt.Errorf("encode the theme index: %w", err)
	}

	return paths, writeIfChanged(filepath.Join(dir, indexFile), data)
}

var parenthesised = regexp.MustCompile(`\s*\([^)]*\)`)

// shortAuthor is the author as the picker's narrow column wants it: links in parentheses are dropped, and a bare
// GitHub link becomes the owner's name.
func shortAuthor(author string) string {
	author = strings.TrimSpace(parenthesised.ReplaceAllString(author, ""))

	if rest, ok := strings.CutPrefix(author, "https://github.com/"); ok {
		owner, _, _ := strings.Cut(rest, "/")

		return owner
	}

	return author
}

func writeIfChanged(target string, data []byte) error {
	old, err := os.ReadFile(target) //nolint:gosec // a file this extension wrote
	if err == nil && string(old) == string(data) {
		return nil
	}

	tmp := target + ".tmp"

	err = os.WriteFile(tmp, data, fileMode) //nolint:gosec // the extension's own file
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, target) //nolint:gosec // the extension's own file
	if err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}

	return nil
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("crush-base24")

	e.OnEvent(sdk.EventResourcesDiscover, func(ctx sdk.Context, _ map[string]any) (any, error) {
		agentDir, err := sdk.AgentDir()
		if err != nil {
			return nil, fmt.Errorf("find the agent directory: %w", err)
		}

		themes, _ := Themes()

		paths, err := Write(Dir(agentDir), themes)
		if err != nil {
			return nil, err
		}

		go applyConfigured(ctx)

		return map[string]any{"themePaths": paths}, nil
	})

	return e
}

// applyConfigured selects the configured Base24 theme. PiG reads the theme setting before any extension has written
// its theme files, so on a first run, or after a scheme update, it does not know the theme yet and falls back; PiG
// loads the discovered themes only after the handler returns, hence the retries.
func applyConfigured(ctx sdk.Context) {
	name := configuredTheme()
	if name == "" {
		return
	}

	for range applyTries {
		time.Sleep(applyWait)

		if ok, _ := ctx.SetTheme(name); ok {
			return
		}
	}
}

// configuredTheme is the global theme setting when it names one of this extension's themes, else "".
func configuredTheme() string {
	agentDir, err := sdk.AgentDir()
	if err != nil {
		return ""
	}

	data, err := os.ReadFile(filepath.Join(agentDir, "settings.json")) //nolint:gosec // PiG's settings file
	if err != nil {
		return ""
	}

	var settings struct {
		Theme string `json:"theme"`
	}

	if json.Unmarshal(data, &settings) != nil || !strings.HasPrefix(settings.Theme, Prefix) {
		return ""
	}

	return settings.Theme
}
