package sidebar

import (
	"os"
	"strconv"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"github.com/8-six/pig-crush/frontend/style"
)

// pathLines puts the branch and its git status above the working directory, which is shortened fish-style when it does
// not fit.
func pathLines(p style.Palette, f fe.Footer, git *Git, width int) []string {
	var lines []string

	if f.GitBranch != "" {
		branch := p.Fg(style.FgMoreSubtle, f.GitBranch)
		if marks := gitMarks(p, git); marks != "" {
			branch += " " + marks
		}

		lines = append(lines, ansi.Truncate(branch, width, style.Ellipsis))
	}

	return append(lines, p.Fg(style.FgMoreSubtle, ShortenPath(f.Cwd, homeDir(), width)))
}

// gitMarks is the status after the branch, starship-like: the operation in progress, then the counts that are not zero
// as ⇣ behind, ⇡ ahead, * stashes, ~ conflicts, + staged, ! unstaged and ? untracked.
func gitMarks(p style.Palette, g *Git) string {
	if g == nil {
		return ""
	}

	var parts []string

	if g.State != "" {
		parts = append(parts, p.Fg(style.Warning, g.State))
	}

	counts := []struct {
		glyph string
		n     int
		token style.Token
	}{
		{style.GitBehind, g.Behind, style.Info},
		{style.GitAhead, g.Ahead, style.Info},
		{"*", g.Stashes, style.FgSubtle},
		{"~", g.Conflicts, style.Error},
		{"+", g.Staged, style.Success},
		{"!", g.Unstaged, style.Warning},
		{"?", g.Untracked, style.FgSubtle},
	}

	for _, c := range counts {
		if c.n > 0 {
			parts = append(parts, p.Fg(c.token, c.glyph+strconv.Itoa(c.n)))
		}
	}

	return strings.Join(parts, " ")
}

// homeDir is the user's home directory, "" when unknown.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return home
}

// ShortenPath fits path into width cells the way fish's prompt_pwd does: home becomes "~", then the directories shorten
// to their first letter (a hidden one keeps its dot) from the left, one at a time and only as far as needed. The last
// component stays whole. If even that is too wide the left end is cut behind an ellipsis.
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
	cut := ansi.StringWidth(joined) - width + 1
	tail := ansi.TruncateLeft(joined, cut, "")

	// A wide rune cut in half leaves its other half behind, so cut on until the ellipsis and the tail fit.
	for ansi.StringWidth(tail) > width-1 {
		cut++
		tail = ansi.TruncateLeft(joined, cut, "")
	}

	return style.Ellipsis + tail
}

// initial is the first letter of a directory name, with its dot when it is hidden; a letter is a whole grapheme, so an
// emoji with modifiers is never cut.
func initial(dir string) string {
	if rest, hidden := strings.CutPrefix(dir, "."); hidden && rest != "" {
		return "." + firstGrapheme(rest)
	}

	return firstGrapheme(dir)
}

func firstGrapheme(text string) string {
	graphemes := uniseg.NewGraphemes(text)
	graphemes.Next()

	return graphemes.Str()
}
