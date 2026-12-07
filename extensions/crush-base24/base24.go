// Package crushbase24 is the crush-base24 extension of pig-crush. It converts embedded Base24 schemes into PiG themes.
package crushbase24

import (
	"cmp"
	"fmt"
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
