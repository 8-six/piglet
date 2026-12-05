package editor

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

// Action is an editing key that PiG's editor does not take but the frontend carries out with Env.Edit and Env.Undo.
type Action int

// The actions of Decode.
const (
	DeleteWordBack Action = iota + 1
	DeleteWordForward
	DocStart
	DocEnd
	Undo
	Redo
)

// Modifier bits of CSI u and xterm, after the offset of one; lock keys are ignored.
const (
	modShift = 1
	modAlt   = 2
	modCtrl  = 4
	modLocks = 64 | 128

	codeBackspace = "127"
	codeUndo      = "122" // z
	codeUndoUpper = "90"  // Z
)

// Decode reads input as one of the actions: ctrl+backspace, ctrl+delete and alt+delete, ctrl+home and ctrl+end,
// ctrl+z (undo) and ctrl+shift+z (redo). It reads kitty CSI u (with event types and alternate keys, releases are not
// keys), xterm's modified CSI forms and modifyOtherKeys. A legacy byte, such as ctrl+z's suspend or 0x08, is not an
// action: PiG keeps them.
func Decode(input string) (Action, bool) {
	body, ok := strings.CutPrefix(input, "\x1b[")
	if !ok || body == "" {
		return 0, false
	}

	final := body[len(body)-1]
	params := body[:len(body)-1]

	if final == '~' {
		if rest, ok := strings.CutPrefix(params, "27;"); ok { // modifyOtherKeys: 27;mods;code
			mods, code, _ := strings.Cut(rest, ";")

			return decodeKey(code, mods, "u")
		}
	}

	keys, mods, _ := strings.Cut(params, ";")
	code, _, _ := strings.Cut(keys, ":")

	return decodeKey(code, mods, string(final))
}

// keyActions lists each key: its final byte, code and modifiers.
//
//nolint:gochecknoglobals // fixed table
var keyActions = []struct {
	final, code string
	mods        int
	action      Action
}{
	{"u", codeBackspace, modCtrl, DeleteWordBack},
	{"~", "3", modCtrl, DeleteWordForward},
	{"~", "3", modAlt, DeleteWordForward},
	{"H", "1", modCtrl, DocStart},
	{"~", "1", modCtrl, DocStart},
	{"F", "1", modCtrl, DocEnd},
	{"~", "4", modCtrl, DocEnd},
	{"u", codeUndo, modCtrl, Undo},
	{"u", codeUndo, modCtrl | modShift, Redo},
	{"u", codeUndoUpper, modCtrl | modShift, Redo},
}

// decodeKey maps a key code and modifiers ("mods[:event]") to an action; final is u, ~, H or F.
func decodeKey(code, modField, final string) (Action, bool) {
	modText, event, _ := strings.Cut(modField, ":")
	if event != "" && event != "1" && event != "2" {
		return 0, false
	}

	number, err := strconv.Atoi(modText)
	if err != nil || number < 1 {
		return 0, false
	}

	mods := (number - 1) &^ modLocks

	for _, key := range keyActions {
		if key.final == final && key.code == code && key.mods == mods {
			return key.action, true
		}
	}

	return 0, false
}

type class int

const (
	space class = iota
	word
	punct
)

func classOf(r rune) class {
	switch {
	case unicode.IsSpace(r):
		return space
	case unicode.IsLetter(r), unicode.IsDigit(r), r == '_':
		return word
	default:
		return punct
	}
}

// WordStart is the offset (in runes) where the word before offset begins: spaces are skipped, then the run of letters
// and digits or of punctuation.
func WordStart(text []rune, offset int) int {
	i := min(max(offset, 0), len(text))

	for i > 0 && classOf(text[i-1]) == space {
		i--
	}

	if i == 0 {
		return 0
	}

	kind := classOf(text[i-1])
	for i > 0 && classOf(text[i-1]) == kind {
		i--
	}

	return i
}

// WordEnd is the offset (in runes) where the word after offset ends.
func WordEnd(text []rune, offset int) int {
	i := min(max(offset, 0), len(text))

	for i < len(text) && classOf(text[i]) == space {
		i++
	}

	if i == len(text) {
		return i
	}

	kind := classOf(text[i])
	for i < len(text) && classOf(text[i]) == kind {
		i++
	}

	return i
}

// units counts the UTF-16 code units of runes.
func units(runes []rune) int { return len(utf16.Encode(runes)) }

func units16(runes []rune) []uint16 { return utf16.Encode(runes) }

// ActionEdit is the edit an action makes to text with the cursor at cursor (UTF-16 units); ok is false when it changes
// nothing or is not an edit (Undo, Redo).
func ActionEdit(action Action, text string, cursor int) (edit fe.Edit, ok bool) {
	runes := []rune(text)
	length := units(runes)
	cursor = min(max(cursor, 0), length)

	at := 0 // the cursor as a rune offset

	for at < len(runes) && units(runes[:at+1]) <= cursor {
		at++
	}

	edit = fe.Edit{Len: length}

	switch action { //nolint:exhaustive // Undo and Redo are not edits
	case DeleteWordBack:
		from := units(runes[:WordStart(runes, at)])
		edit.From, edit.To, edit.Cursor = from, cursor, from
	case DeleteWordForward:
		edit.From, edit.To, edit.Cursor = cursor, units(runes[:WordEnd(runes, at)]), cursor
	case DocStart:
		edit.From, edit.To, edit.Cursor = cursor, cursor, 0
	case DocEnd:
		edit.From, edit.To, edit.Cursor = cursor, cursor, length
	default:
		return fe.Edit{}, false
	}

	return edit, edit.From != edit.To || edit.Cursor != cursor
}

// ReplaceAll is the edit that makes next the editor's whole text, the cursor at its end.
func ReplaceAll(current, next string) fe.Edit {
	length := len(utf16.Encode([]rune(current)))

	return fe.Edit{From: 0, To: length, Text: next, Cursor: len(utf16.Encode([]rune(next))), Len: length}
}
