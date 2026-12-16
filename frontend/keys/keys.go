// Package keys decodes the raw input of one key press: legacy bytes, xterm CSI and SS3 forms and the kitty keyboard
// protocol (flags 7: modifiers, event types, alternate keys), which PiG's own overlays do not all understand.
package keys

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Name is the key pressed.
type Name int

// The keys Parse knows; anything else is Unknown.
const (
	Unknown Name = iota
	Text         // printable text, in Key.Text
	Up
	Down
	Left
	Right
	PageUp
	PageDown
	Home
	End
	Enter
	Escape
	Tab
	Backspace
	Delete
	Insert
)

// Key is one press. Shift, Ctrl and Alt are the modifiers held; for Text with Ctrl or Alt, Text is the base character.
type Key struct {
	Name             Name
	Text             string
	Shift, Ctrl, Alt bool
	Release          bool // a kitty key release, which is never an action
}

// Char reports whether k is the plain or shifted printable character c with Ctrl held, such as ctrl+c.
func (k Key) Char(c string) bool { return k.Name == Text && k.Ctrl && !k.Alt && k.Text == c }

// Plain reports a Text key with no Ctrl or Alt: typing.
func (k Key) Plain() bool { return k.Name == Text && !k.Ctrl && !k.Alt }

const (
	modShift = 1
	modAlt   = 2
	modCtrl  = 4
	modCaps  = 64

	csiPrefix = "\x1b["
	ss3Prefix = "\x1bO"
	escByte   = 0x1b
	eventRel  = 3
	kittyBase = 57344 // codes from here are private-use keypad and function keys

	codeTab        = 9
	codeEnter      = 13
	codeEscape     = 27
	codeBackspace  = 127
	codeBackspace8 = 8

	keypadFirst = 57399 // KP_0; the keypad block runs to KP_Delete
	keypadLast  = 57426

	keypadEnter     = 57414
	keypadEqual     = 57415
	keypadSeparator = 57416
	keypadLeft      = 57417 // KP_Left; the named keys follow
)

// keypadText are the keypad keys that type a character, from KP_0.
const keypadText = "0123456789./*-+"

// keypadNamed are the keypad keys that act as the key of the same name, from KP_Left.
//
//nolint:gochecknoglobals // fixed table
var keypadNamed = []Name{Left, Right, Up, Down, PageUp, PageDown, Home, End, Insert, Delete}

// keypadKey maps a kitty keypad code to the key it stands for; ok is false for the ones with no use here.
func keypadKey(code int) (Key, bool) {
	switch {
	case code < keypadFirst || code > keypadLast:
		return Key{}, false
	case code-keypadFirst < len(keypadText):
		return Key{Name: Text, Text: string(keypadText[code-keypadFirst])}, true
	case code == keypadEnter:
		return Key{Name: Enter}, true
	case code == keypadEqual:
		return Key{Name: Text, Text: "="}, true
	case code == keypadSeparator:
		return Key{Name: Text, Text: ","}, true
	case code >= keypadLeft:
		return Key{Name: keypadNamed[code-keypadLeft]}, true
	default:
		return Key{}, false
	}
}

//nolint:gochecknoglobals // the CSI u codes of the named keys
var codeNames = map[int]Name{
	codeTab: Tab, codeEnter: Enter, codeEscape: Escape, codeBackspace: Backspace, codeBackspace8: Backspace,
}

// IsTerminalReply reports whether input is the terminal answering a query rather than the user typing: a CSI ?
// reply, an OSC report or a DCS sequence.
func IsTerminalReply(input string) bool {
	return strings.HasPrefix(input, "\x1b[?") || strings.HasPrefix(input, "\x1b]") || strings.HasPrefix(input, "\x1bP")
}

// Parse decodes input as one key press. ok is false for what is not a key: terminal replies (CSI ?, OSC, DCS), mouse
// reports, bracketed paste and the empty string.
func Parse(input string) (key Key, ok bool) {
	switch {
	case input == "" || IsTerminalReply(input):
		return Key{}, false
	case strings.HasPrefix(input, csiPrefix):
		return parseCSI(input[len(csiPrefix):])
	case strings.HasPrefix(input, ss3Prefix):
		return parseFinal(input[len(ss3Prefix):])
	case input[0] == escByte:
		return parseAlt(input[1:])
	default:
		return parseLegacy(input)
	}
}

func parseLegacy(input string) (Key, bool) {
	if utf8.RuneCountInString(input) > 1 || !isControl(input) {
		if strings.ContainsFunc(input, unicode.IsControl) {
			return Key{}, false
		}

		return Key{Name: Text, Text: input}, true
	}

	switch input {
	case "\r":
		return Key{Name: Enter}, true
	case "\t":
		return Key{Name: Tab}, true
	case "\x7f", "\x08":
		return Key{Name: Backspace}, true
	case "\n":
		return Key{Name: Text, Text: "j", Ctrl: true}, true
	}

	// ctrl+letter is the letter's code minus 96; the rest of the C0 range has no letter.
	if c := input[0]; c >= 1 && c <= 26 {
		return Key{Name: Text, Text: string(rune('a' + c - 1)), Ctrl: true}, true
	}

	return Key{}, false
}

func isControl(s string) bool { return len(s) == 1 && (s[0] < 0x20 || s[0] == 0x7f) }

// parseAlt reads ESC followed by a key: alt+key.
func parseAlt(rest string) (Key, bool) {
	if rest == "" {
		return Key{Name: Escape}, true
	}

	k, ok := parseLegacy(rest)
	if !ok {
		return Key{}, false
	}

	k.Alt = true

	return k, true
}

func parseCSI(body string) (Key, bool) {
	if body == "" || body[0] == '?' || body[0] == '<' || body[0] == '>' {
		return Key{}, false
	}

	final := body[len(body)-1]
	params := body[:len(body)-1]

	if strings.HasPrefix(params, "200") && final == '~' {
		return Key{}, false // paste markers
	}

	codes, mods, _ := strings.Cut(params, ";")
	mods, _, _ = strings.Cut(mods, ";") // a third field is the text of the key, which flag 8 would send

	if final == 'Z' {
		k := Key{Name: Tab, Shift: true}

		return withMods(k, mods)
	}

	if final == '~' {
		if rest, ok := strings.CutPrefix(params, "27;"); ok { // modifyOtherKeys: 27;mods;code
			m, code, _ := strings.Cut(rest, ";")

			return parseCode(code, m)
		}
	}

	return parseFinalCodes(string(final), codes, mods)
}

func parseFinal(rest string) (Key, bool) {
	if len(rest) != 1 {
		return Key{}, false
	}

	return parseFinalCodes(rest, "", "")
}

// parseFinalCodes maps a CSI or SS3 final byte and its first parameter to a key.
func parseFinalCodes(final, codes, mods string) (Key, bool) {
	var k Key

	first, _, _ := strings.Cut(codes, ":")

	switch final {
	case "A":
		k.Name = Up
	case "B":
		k.Name = Down
	case "C":
		k.Name = Right
	case "D":
		k.Name = Left
	case "H":
		k.Name = Home
	case "F":
		k.Name = End
	case "~":
		k.Name = tilde(first)
	case "u":
		return parseCode(codes, mods)
	default:
		return Key{}, false
	}

	if k.Name == Unknown {
		return Key{}, false
	}

	return withMods(k, mods)
}

func tilde(code string) Name {
	switch code {
	case "1", "7":
		return Home
	case "2":
		return Insert
	case "3":
		return Delete
	case "4", "8":
		return End
	case "5":
		return PageUp
	case "6":
		return PageDown
	default:
		return Unknown
	}
}

// parseCode reads a CSI u key: code[:shifted[:base]] with the modifier field and optional text.
func parseCode(codes, mods string) (Key, bool) {
	first, rest, _ := strings.Cut(codes, ":")
	shifted, _, _ := strings.Cut(rest, ":")

	code, err := strconv.Atoi(first)
	if err != nil {
		return Key{}, false
	}

	k := Key{Name: codeNames[code]}

	if kp, ok := keypadKey(code); ok {
		k = kp
	}

	if k.Name == Unknown {
		r, ok := printable(first)
		if !ok {
			return Key{}, false
		}

		k = Key{Name: Text, Text: string(r)}
	}

	out, ok := withMods(k, mods)
	if !ok || out.Name != Text || !out.Shift {
		return out, ok
	}

	if r, ok := printable(shifted); ok {
		out.Text = string(r)
	}

	return out, true
}

// printable is the character a decimal code stands for, when it is one that can be typed.
func printable(code string) (rune, bool) {
	n, err := strconv.ParseInt(code, 10, 32)
	if err != nil || n < ' ' || n >= kittyBase || !utf8.ValidRune(rune(n)) {
		return 0, false
	}

	return rune(n), true
}

// withMods applies "mods[:event]", where mods is the bitmask plus one.
func withMods(k Key, field string) (Key, bool) {
	text, event, _ := strings.Cut(field, ":")
	if text == "" {
		return k, true
	}

	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return Key{}, false
	}

	bits := n - 1
	k.Shift, k.Alt, k.Ctrl = bits&modShift != 0, bits&modAlt != 0, bits&modCtrl != 0
	k.Release = event == strconv.Itoa(eventRel)

	// Caps lock is a lock bit: it makes a bare letter a capital, as the terminal would have typed it.
	if bits&modCaps != 0 && k.Name == Text && !k.Shift && !k.Ctrl && !k.Alt {
		k.Text = strings.ToUpper(k.Text)
	}

	return k, true
}
