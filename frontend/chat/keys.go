package chat

import (
	"strconv"
	"strings"
)

// Key is a chat scroll key.
type Key int

// Chat scroll keys.
const (
	KeyPageUp Key = iota + 1
	KeyPageDown
	KeyTop    // ctrl+home
	KeyBottom // ctrl+end
)

const (
	kittyKeypadPageUp   = 57421 // CSI u code of the keypad PageUp, which kitty sends for it in its enhanced mode
	kittyKeypadPageDown = 57422
	kittyKeypadHome     = 57423
	kittyKeypadEnd      = 57424

	modCtrl   = 4 // bit of the modifier field, which is the bitmask plus one
	modAlt    = 2
	evRelease = "3"
)

// DecodeKey reads one chat scroll key from raw input: the legacy `CSI 5 ~` forms and the kitty keyboard protocol ones,
// with a modifier field and an event type (`CSI 5;1:1 ~`, `CSI 57421;1:3 u`). A key release is a key that is
// recognised and ignored: it returns (0, true) so it reaches nobody. Home and End count only with ctrl.
func DecodeKey(input string) (key Key, ok bool) {
	rest, found := strings.CutPrefix(input, "\x1b[")
	if !found || rest == "" {
		return 0, false
	}

	final := rest[len(rest)-1]
	body := rest[:len(rest)-1]
	keys, mods, _ := strings.Cut(body, ";")
	code, _, _ := strings.Cut(keys, ":")
	mod, event, _ := strings.Cut(mods, ":")

	key = decodeCode(final, code)
	if key == 0 {
		return 0, false
	}

	if event == evRelease {
		return 0, true
	}

	if key == KeyTop || key == KeyBottom {
		bits, err := strconv.Atoi(mod)
		if err != nil || (bits-1)&modCtrl == 0 || (bits-1)&modAlt != 0 {
			return 0, false
		}
	}

	return key, true
}

//nolint:gochecknoglobals // the key tables
var (
	// tildeKeys are the `CSI n ~` codes; 1 and 4 are the xterm names of Home and End, 7 and 8 the rxvt ones.
	tildeKeys = map[string]Key{"5": KeyPageUp, "6": KeyPageDown, "1": KeyTop, "7": KeyTop, "4": KeyBottom, "8": KeyBottom}
	// uKeys are the CSI u codes of the keypad keys.
	uKeys = map[string]Key{
		strconv.Itoa(kittyKeypadPageUp): KeyPageUp, strconv.Itoa(kittyKeypadPageDown): KeyPageDown,
		strconv.Itoa(kittyKeypadHome): KeyTop, strconv.Itoa(kittyKeypadEnd): KeyBottom,
	}
)

func decodeCode(final byte, code string) Key {
	switch {
	case final == '~':
		return tildeKeys[code]
	case final == 'u':
		return uKeys[code]
	case final == 'H' && (code == "" || code == "1"):
		return KeyTop
	case final == 'F' && (code == "" || code == "1"):
		return KeyBottom
	default:
		return 0
	}
}
