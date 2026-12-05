package sidebar

import (
	"os"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// homeDir is the user's home directory, "" when unknown.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return home
}

// ShortenPath fits path into width cells the way fish's prompt_pwd does: home becomes "~", then the directories
// shorten to their first letter (a hidden one keeps its dot) from the left, one at a time and only as far as needed.
// The last component stays whole. If even that is too wide the left end is cut behind an ellipsis.
func ShortenPath(path, home string, width int) string {
	if home != "" && home != "/" && (path == home || strings.HasPrefix(path, home+"/")) {
		path = "~" + strings.TrimPrefix(path, home)
	}

	if ansi.StringWidth(path) <= width {
		return path
	}

	parts := strings.Split(path, "/")

	// parts[0] is "" for an absolute path or "~"; neither shortens. The last part never does.
	for i := 1; i < len(parts)-1; i++ {
		parts[i] = initial(parts[i])

		if joined := strings.Join(parts, "/"); ansi.StringWidth(joined) <= width {
			return joined
		}
	}

	if width < 1 {
		return ""
	}

	joined := strings.Join(parts, "/")

	return style.Ellipsis + ansi.TruncateLeft(joined, ansi.StringWidth(joined)-width+1, "")
}

// initial is the first letter of a directory name, with its dot when it is hidden.
func initial(dir string) string {
	runes := []rune(dir)

	if len(runes) > 1 && runes[0] == '.' {
		return string(runes[:2])
	}

	return string(runes[:min(1, len(runes))])
}
