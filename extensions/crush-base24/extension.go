// Package crushbase24 is the crush-base24 extension of pig-crush. It converts embedded Base24 schemes into PiG themes.
package crushbase24

import (
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Prefix starts the id of every theme this extension registers.
const Prefix = "base24-"

const (
	subtleRatio   = 3.02  // readable muted text, with a margin over 3:1
	accentRatio   = 3.02  // readable accents and status colours
	textRatio     = 7.0   // base05 on base00
	selectRatio   = 4.5   // fgBase on the selection
	poleLuminance = 0.179 // background luminance at which black and white read equally well
	darkLimit     = 0.4   // base00 luminance below which a scheme without a variant counts as dark

	washShare      = 0.2  // how much of a status colour tints a card background
	highlightShare = 0.3  // the same for a search match
	cardLift       = 0.06 // how far base00 moves toward the text for a card that base01 would not set apart
	cardMinimum    = 1.03 // contrast below which base01 does not set a card apart from base00
	halfway        = 0.5
)

// scheme is one embedded Base24 scheme.
type scheme struct {
	Name    string            `json:"name"`
	Author  string            `json:"author"`
	Variant string            `json:"variant"`
	Palette map[string]string `json:"palette"`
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
var slots = []string{ //nolint:gochecknoglobals // spec slots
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
		slot: slot, bg: bg, fg: fg, fgSubtle: subtle,
		fgMoreSubtle: ensure(mix(slot["base04"], slot["base03"], halfway), bg, pole, subtleRatio),
		fgMostSubtle: slot["base03"], primary: accent("base0E"), secondary: accent("base0D"), bgLeast: least,
		bgLess: slot["base02"], bgMost: most, separator: slot["base03"], success: accent("base0B"),
		successMore: accent("base14"), error: accent("base08"), errorMore: accent("base12"), warning: accent("base0A"),
		info: accent("base0C"), infoMore: accent("base15"), number: accent("base09"), thinkingHi: accent("base17"),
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

var errColour = errors.New("colour is not rrggbb")

// sRGB constants of the WCAG luminance and contrast formulas, and the width of a colour in hex.
const (
	hexDigits  = 6
	byteMask   = 0xff
	byteMax    = 255
	srgbKnee   = 0.03928
	srgbLinear = 12.92
	srgbOffset = 0.055
	srgbScale  = 1.055
	srgbGamma  = 2.4
	contrastLo = 0.05
	redShift   = 16
	greenShift = 8
)

// rgb is a colour with channels in 0..1.
type rgb [3]float64

// parseHex reads "#rrggbb" or "rrggbb".
func parseHex(hex string) (rgb, error) {
	text := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(text) != hexDigits {
		return rgb{}, fmt.Errorf("%w: %q", errColour, hex)
	}

	value, err := strconv.ParseUint(text, 16, 32)
	if err != nil {
		return rgb{}, fmt.Errorf("colour %q: %w", hex, err)
	}

	channel := func(shift uint) float64 { return float64(value>>shift&byteMask) / byteMax }

	return rgb{channel(redShift), channel(greenShift), channel(0)}, nil
}

func (c rgb) hex() string {
	channel := func(v float64) int { return int(math.Round(min(max(v, 0), 1) * byteMax)) }

	return fmt.Sprintf("#%02x%02x%02x", channel(c[0]), channel(c[1]), channel(c[2]))
}

// luminance is the WCAG relative luminance.
func (c rgb) luminance() float64 {
	lin := func(v float64) float64 {
		if v <= srgbKnee {
			return v / srgbLinear
		}

		return math.Pow((v+srgbOffset)/srgbScale, srgbGamma)
	}

	return 0.2126*lin(c[0]) + 0.7152*lin(c[1]) + 0.0722*lin(c[2])
}

// contrast is the WCAG contrast ratio, 1 to 21.
func contrast(a, b rgb) float64 {
	hi, lo := a.luminance(), b.luminance()
	if lo > hi {
		hi, lo = lo, hi
	}

	return (hi + contrastLo) / (lo + contrastLo)
}

// mix is a blended with b by t (0 gives a, 1 gives b).
func mix(a, b rgb, t float64) rgb {
	return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

// ensure moves c toward fg in 5% steps until it reads on bg at the given ratio; fg itself is the last resort.
func ensure(c, bg, fg rgb, ratio float64) rgb {
	const step = 0.05

	for t := 0.0; t < 1; t += step {
		if candidate := mix(c, fg, t); contrast(candidate, bg) >= ratio {
			return candidate
		}
	}

	return fg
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

const (
	applyTries = 50
	applyWait  = 100 * time.Millisecond
)

// applyConfigured selects the configured Base24 theme.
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

// Dir is where the theme files and the index are written: <agentDir>/pig-crush/themes, which both this extension and
// the frontend can find without talking to each other.
func Dir(agentDir string) string {
	return filepath.Join(agentDir, "pig-crush", "themes")
}

// File modes and the name of the index the frontend reads.
const (
	dirMode  = 0o755
	fileMode = 0o644

	indexFile = "index.json"
)

// file is the theme as PiG's theme format wants it.
type file struct {
	Name       string            `json:"name"`
	Appearance string            `json:"appearance"`
	Colors     map[string]string `json:"colors"`
	Export     map[string]string `json:"export"`
}

// Write puts one JSON file per theme and the index into dir, touching only files whose content changed, and returns the
// theme file paths in picker order.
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

// shortAuthor is the author as the picker's narrow column wants it: links in parentheses are dropped, and a bare GitHub
// link becomes the owner's name.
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

	err = os.Rename(tmp, target)
	if err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}

	return nil
}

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

//go:embed schemes/*.yaml
var schemes embed.FS

// Themes parses every embedded scheme, sorted by name. A scheme that does not parse is skipped and reported.
func Themes() ([]Theme, []error) {
	files, err := schemes.ReadDir("schemes")
	if err != nil {
		return nil, []error{fmt.Errorf("read embedded schemes: %w", err)}
	}

	var (
		themes []Theme
		errs   []error
	)

	for _, file := range files {
		stem := strings.TrimSuffix(file.Name(), path.Ext(file.Name()))

		data, err := schemes.ReadFile("schemes/" + file.Name())
		if err != nil {
			errs = append(errs, fmt.Errorf("read scheme %s: %w", stem, err))

			continue
		}

		var raw scheme

		err = json.Unmarshal(data, &raw)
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
