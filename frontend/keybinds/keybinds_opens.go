package keybinds

import (
	"strings"

	"github.com/8-six/pig-crush/frontend/keys"
)

// Opens reports whether input opens the overlay: ctrl+/ always, and a plain "?" while the composer is empty, so typing
// a question mark into text still types it. A legacy 0x1f is PiG's undo (ctrl+-) and never opens it.
func Opens(input string, composerEmpty bool) bool {
	k, ok := keys.Parse(input)
	if !ok || k.Release {
		return false
	}

	return k.Char("/") || (composerEmpty && k.Plain() && k.Text == "?")
}

// OpensCommands reports whether input is ctrl+p, which opens the commands overlay in place of PiG's next-model key.
func OpensCommands(input string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Char("p") && !k.Shift
}

// OpensSettings reports whether input is ctrl+, (kitty keyboard protocol), which opens the tabbed settings dialog.
func OpensSettings(input string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Char(",") && !k.Shift
}

// OpensModel reports whether input is ctrl+l, PiG's own model key, which opens the one model overlay instead of PiG's
// selector so every road to the model list looks the same.
func OpensModel(input string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Char("l") && !k.Shift
}

// OpensSessions reports whether input is ctrl+shift+j, which toggles the session list where the terminal sends it
// (kitty keyboard protocol).
func OpensSessions(input string) bool { return chord(input, "j") }

// OpensContext reports whether input is ctrl+shift+c, which toggles the Context overlay where the terminal sends it
// (kitty keyboard protocol); a legacy ctrl+c is PiG's and never opens it.
func OpensContext(input string) bool {
	return chord(input, "c")
}

// OpensCheckpoints reports whether input is ctrl+shift+k, which toggles the Checkpoints overlay where the terminal
// sends it (kitty keyboard protocol).
func OpensCheckpoints(input string) bool {
	return chord(input, "k")
}

// OpensAgents reports whether input is ctrl+shift+a, which toggles the Agents overlay where the terminal sends it
// (kitty keyboard protocol).
func OpensAgents(input string) bool {
	return chord(input, "a")
}

// OpensQuota reports whether input is ctrl+shift+u, which toggles the Quota overlay where the terminal sends it (kitty
// keyboard protocol).
func OpensQuota(input string) bool {
	return chord(input, "u")
}

// OpensPruned reports whether input is ctrl+shift+r, which toggles the Pruned overlay where the terminal sends it
// (kitty keyboard protocol).
func OpensPruned(input string) bool { return chord(input, "r") }

// OpensTodo reports whether input is ctrl+shift+t, which toggles the To-Do overlay where the terminal sends it (kitty
// keyboard protocol).
func OpensTodo(input string) bool { return chord(input, "t") }

// chord reports whether input is ctrl+shift and letter, pressed rather than released. Only a terminal with the kitty
// keyboard protocol tells ctrl+shift+letter from ctrl+letter, so a legacy terminal never sends one.
func chord(input, letter string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Ctrl && k.Shift && !k.Alt && strings.EqualFold(k.Text, letter)
}
