package style

import (
	"fmt"
	"math"
)

// minContrast is the least contrast WCAG AA asks of text.
const minContrast = 4.5

// textTokens are the tokens that paint text over the page or a card.
var textTokens = []Token{ //nolint:gochecknoglobals // a fixed list
	Text, TextMuted, TextSubtle, FgMostSubtle, Accent, Info, Success, Warning, Error, Chip,
	SuccessMoreSubtle, InfoMoreSubtle, DiffAdded, DiffRemoved, DiffContext, ToolTitle, ToolOutput,
	MdHeading, MdLink, MdLinkURL, MdCode, MdCodeBlock, MdQuote, MdListBullet,
}

// darkenText darkens the text of a light palette until it reads on every card.
func (p Palette) darkenText() {
	for _, token := range textTokens {
		if hex, ok := p[token]; ok {
			p[token] = p.readable(hex)
		}
	}
}

// readable is hex, darkened in small steps until it has minContrast on the darkest card of a light palette.
func (p Palette) readable(hex string) string {
	const step = 0.98

	text, ok := parseHex(hex)
	if !ok {
		return hex
	}

	back := 1.0

	for _, token := range []Token{BgBase, BgLessVisible, Surface} {
		if rgb, known := p.rgb(token); known {
			back = min(back, luminance(rgb))
		}
	}

	const flare = 0.05 // WCAG's allowance for light the screen reflects

	for (back+flare)/(luminance(text)+flare) < minContrast && text != [3]int{} {
		for i := range text {
			text[i] = int(float64(text[i]) * step)
		}

		hex = fmt.Sprintf("#%02x%02x%02x", text[0], text[1], text[2])
	}

	return hex
}

// luminance is WCAG's relative luminance, 0 for black and 1 for white.
func luminance(rgb [3]int) float64 {
	var channel [3]float64

	for i, v := range rgb {
		c := float64(v) / 255 //nolint:mnd // a channel's highest value
		if c <= 0.04045 {     //nolint:mnd // sRGB's linear part
			channel[i] = c / 12.92 //nolint:mnd // as above
		} else {
			channel[i] = math.Pow((c+0.055)/1.055, 2.4) //nolint:mnd // sRGB's curve
		}
	}

	return 0.2126*channel[0] + 0.7152*channel[1] + 0.0722*channel[2]
}
