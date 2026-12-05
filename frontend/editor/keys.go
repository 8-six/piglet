package editor

import (
	"strings"
	"unicode/utf16"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

// IsNewline reports whether input is ctrl+j or shift+enter: a raw line feed, CSI u (with optional event type and
// alternate-key fields, as kitty sends them) or xterm modifyOtherKeys. Key releases are not newlines. Enter itself is a
// carriage return and stays with PiG.
func IsNewline(input string) bool {
	if input == "\n" {
		return true
	}

	if body, ok := strings.CutSuffix(strings.TrimPrefix(input, "\x1b["), "u"); ok && body != input {
		return csiUNewline(body)
	}

	if body, ok := strings.CutSuffix(strings.TrimPrefix(input, "\x1b[27;"), "~"); ok && body != input {
		return body == "2;13"
	}

	return false
}

// csiUNewline decodes "code[:alt...][;mods[:event]]" and accepts shift+enter and ctrl+j presses and repeats.
func csiUNewline(body string) bool {
	keys, mods, _ := strings.Cut(body, ";")
	key, _, _ := strings.Cut(keys, ":")
	mod, event, _ := strings.Cut(mods, ":")

	if event != "" && event != "1" && event != "2" {
		return false
	}

	switch key + ";" + mod {
	case "13;2", "106;5":
		return true
	default:
		return false
	}
}

// NewlineEdit inserts a line break at the cursor; cursor is a UTF-16 offset into text.
func NewlineEdit(text string, cursor int) fe.Edit {
	length := len(utf16.Encode([]rune(text)))
	cursor = min(max(cursor, 0), length)

	return fe.Edit{From: cursor, To: cursor, Text: "\n", Cursor: cursor + 1, Len: length}
}
