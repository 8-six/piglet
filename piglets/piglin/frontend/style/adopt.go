package style

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

// Adopter puts rows that an extension painted with PiG's theme into the screen's own colours. The zero value leaves
// colours as they are.
type Adopter struct {
	palette  Palette
	text     map[string]string // "2;r;g;b" of PiG's theme to the sequence of ours
	band     map[string]string
	selected string // what PiG's theme paints the focused row with, as "2;r;g;b"
}

// NewAdopter reads the colours of PiG's theme once, for rows drawn in p.
func NewAdopter(theme *fe.Theme, p Palette) Adopter {
	a := Adopter{palette: p, text: map[string]string{}, band: map[string]string{}}
	if theme == nil {
		return a
	}

	for _, role := range roles {
		key, ok := colorKey(theme.Colors[role.pig])
		if _, taken := a.text[key]; ok && !taken {
			a.text[key] = p.open(false, role.token)
		}
	}

	for _, band := range bands {
		key, ok := colorKey(theme.Colors[band.pig])
		if _, taken := a.band[key]; ok && !taken {
			a.band[key] = p.open(true, band.token)
		}
	}

	a.selected, _ = colorKey(theme.Colors["selectedBg"])

	return a
}

// themed is a text or a background colour as PiG's theme writes it.
var themed = regexp.MustCompile(`\x1b\[([34])8;(2;\d+;\d+;\d+)m`)

// bandOff ends a background.
const bandOff = "\x1b[49m"

// Row is an extension's row in our colours. The band of its focused row becomes the one of our own lists.
func (a Adopter) Row(row string) string {
	if a.selected != "" {
		before, rest, found := strings.Cut(row, "\x1b[48;"+a.selected+"m")
		if found {
			band, after, _ := strings.Cut(rest, bandOff)

			return a.colors(before) + a.focus(ansi.Strip(band)) + a.colors(after)
		}
	}

	return a.colors(row)
}

// Rows is Row for each of rows.
func (a Adopter) Rows(rows []string) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = a.Row(row)
	}

	return out
}

// focus is the band of the focused row. Without colours it is reversed only when it starts with the cursor, as a theme
// may use the same band for more.
func (a Adopter) focus(text string) string {
	if _, ok := a.palette.rgb(Selected); !ok && !strings.HasPrefix(text, icon.Cursor.Lead()) {
		return text
	}

	if rest, ok := strings.CutPrefix(text, icon.Cursor.String()); ok {
		return a.palette.FocusRow(a.palette.Bold(Text, rest), ansi.StringWidth(text))
	}

	return a.palette.Fill(Selected, Text, text)
}

func (a Adopter) colors(row string) string {
	if len(a.text) == 0 || !strings.Contains(row, "\x1b[") {
		return row
	}

	return themed.ReplaceAllStringFunc(row, func(seq string) string {
		of, key := a.text, seq[len("\x1b[38;"):len(seq)-1]
		if seq[2] == '4' {
			of = a.band
		}

		if ours, ok := of[key]; ok {
			return ours
		}

		return seq
	})
}

// open starts a token's colour as a text or a background.
func (p Palette) open(background bool, token Token) string {
	rgb, ok := p.rgb(token)

	switch {
	case ok:
		return string(appendColor(nil, background, rgb))
	case background:
		return bandOff
	case p[token] == faint:
		return "\x1b[2;39m"
	default:
		return "\x1b[39m"
	}
}

// colorKey is "2;r;g;b" of "#rrggbb".
func colorKey(hex string) (string, bool) {
	rgb, ok := parseHex(hex)
	if !ok {
		return "", false
	}

	return "2;" + strconv.Itoa(rgb[0]) + ";" + strconv.Itoa(rgb[1]) + ";" + strconv.Itoa(rgb[2]), true
}
