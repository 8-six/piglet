package style

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/charmbracelet/colorprofile"
)

// Screen writes to out in the colours the terminal has: as they are, as 256 or 16 colours, or none for NO_COLOR and a
// dumb terminal. It reports whether colours show at all.
func Screen(out io.Writer, getenv func(string) string) (screen io.Writer, colored bool) {
	switch p := profile(getenv); p { //nolint:exhaustive // every profile without colours is the default
	case colorprofile.TrueColor:
		return out, true
	case colorprofile.ANSI256, colorprofile.ANSI:
		return &colorprofile.Writer{Forward: out, Profile: p}, true
	default:
		return plainWriter{out}, false
	}
}

// profile is what the environment says of the terminal's colours. The output itself is not asked: PiG may wrap it.
func profile(getenv func(string) string) colorprofile.Profile {
	if getenv("NO_COLOR") != "" {
		return colorprofile.ASCII
	}

	switch strings.ToLower(getenv("COLORTERM")) {
	case "truecolor", "24bit": // tmux and screen convert what their own terminal lacks
		return colorprofile.TrueColor
	}

	env := []string{"TERM=" + getenv("TERM"), "WT_SESSION=" + getenv("WT_SESSION")}

	p := colorprofile.Env(env)
	if p == colorprofile.ANSI && strings.HasPrefix(getenv("TERM"), "xterm") {
		return colorprofile.ANSI256 // as PiG does; no xterm in use has fewer
	}

	return p
}

// plainWriter drops colours and keeps bold, underline and reverse.
type plainWriter struct{ out io.Writer }

// Write writes text without its colours.
func (w plainWriter) Write(text []byte) (int, error) {
	_, err := io.WriteString(w.out, dropColors(string(text)))
	if err != nil {
		return 0, fmt.Errorf("write without colours: %w", err)
	}

	return len(text), nil
}

// dropColors removes the colour parameters of every SGR sequence.
func dropColors(text string) string {
	return sgrSeq.ReplaceAllStringFunc(text, func(seq string) string {
		params := strings.Split(seq[2:len(seq)-1], ";")

		var kept []string

		for i := 0; i < len(params); i++ {
			switch {
			case slices.Contains([]string{"38", "48", "58"}, params[i]) && i+1 < len(params):
				i += extendedColor(params[i+1])
			case isColor(params[i]):
			default:
				kept = append(kept, params[i])
			}
		}

		if len(kept) == 0 {
			return ""
		}

		return "\x1b[" + strings.Join(kept, ";") + "m"
	})
}

// extendedColor is how many parameters follow a 38, 48 or 58 of the given kind: 5;n or 2;r;g;b.
func extendedColor(kind string) int {
	if kind == "2" {
		return 4 //nolint:mnd // the kind and three channels
	}

	return 2 //nolint:mnd // the kind and an index
}

// isColor reports a basic colour parameter, or one that resets a colour or carries it after colons.
func isColor(param string) bool {
	switch len(param) {
	case 0, 1:
		return false
	case 2: //nolint:mnd // 30-49 and 90-97
		return param[0] == '3' || param[0] == '4' || param[0] == '9' || param == "59"
	case 3: //nolint:mnd // 100-107
		return strings.HasPrefix(param, "10")
	default:
		return true
	}
}
