package style

import "strings"

// plainGlyphs are the ASCII signs of the glyphs that screens and extensions draw outside the icon table.
//
//nolint:gochecknoglobals // a constant table
var plainGlyphs = map[rune]rune{
	'─': '-', '━': '-', '═': '-', '│': '|', '┃': '#', '║': '|', '┼': '+', '├': '+', '┤': '+', '┬': '+', '┴': '+',
	'╭': '+', '╮': '+', '╰': '+', '╯': '+', '┌': '+', '┐': '+', '└': '+', '┘': '+', '╱': '/',
	'•': '*', '·': '|', '…': '.', '×': 'x', '−': '-', '–': '-', '—': '-', '↳': '>', '‹': '<', '›': '>',
	'↑': '^', '↓': 'v', '←': '<', '→': '>', '✓': '+', '✗': 'x', '▲': '!', '◆': 'i', '●': '*', '○': '-', '⋯': '~',
	'✦': '*', '✧': '.', '▾': 'v', '▸': '>', '■': '#', '□': '.', '▌': '|', '▏': '|', '░': '.', '▒': '#', '▓': '#',
}

// ASCII is row for a terminal without Unicode: each glyph of ours becomes a sign of one cell. Letters stay.
func ASCII(row string) string {
	return strings.Map(func(r rune) rune {
		switch sign, ok := plainGlyphs[r]; {
		case ok:
			return sign
		case r >= '▁' && r <= '█', r >= '▉' && r <= '▎':
			return '#'
		case r >= '⠀' && r <= '⣿': // braille
			return '*'
		default:
			return r
		}
	}, row)
}
