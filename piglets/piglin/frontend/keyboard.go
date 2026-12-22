package frontend

import "regexp"

// extendedKey is a key only a terminal with the kitty keyboard protocol, or with xterm's modifyOtherKeys, sends.
var extendedKey = regexp.MustCompile(`^\x1b\[(\d[\d:;]*u|27;\d+;\d+~)$`)

// noteKeyboard learns from input whether the terminal can send every key, such as ctrl+shift+c. PiG keeps the
// terminal's answer about the protocol to itself, but with it the release of the first letter typed is enough.
func (s *session) noteKeyboard(input string) {
	if s.kitty || !extendedKey.MatchString(input) {
		return
	}

	s.kitty = true

	if s.overlayOpen() {
		_ = s.paint() // the keys it shows changed; a failed repaint is retried by the next one
	}
}
