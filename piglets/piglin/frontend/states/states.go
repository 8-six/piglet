// Package states is the empty, error and loading blocks of every screen.
package states

import (
	"regexp"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

var errorPrefix = regexp.MustCompile(`(?i)^(?:ext-tool-error:|tool error:|error:)\s*`)

// CleanError removes a raw tool-error prefix from an error message.
func CleanError(message string) string {
	trimmed := strings.TrimSpace(message)
	trimmed = errorPrefix.ReplaceAllString(trimmed, "")

	return strings.TrimSpace(trimmed)
}

// Empty is the empty-state block: what is missing, and one line on what to do, wrapped to width.
func Empty(palette style.Palette, title, hint string, width int) []string {
	width = max(1, width)

	out := []string{palette.Bold(style.Text, ansi.Truncate(title, width, style.Ellipsis))}
	if hint != "" {
		for line := range strings.SplitSeq(ansi.Wrap(hint, width, ""), "\n") {
			out = append(out, palette.Fg(style.TextMuted, line))
		}
	}

	return out
}

// Error is the error block: the glyph and the title, then the wrapped message with any raw tool-error prefix removed.
func Error(palette style.Palette, title, message string, width int) []string {
	clean := CleanError(message)
	if clean == "" {
		clean = "Something went wrong."
	}

	mark := icon.Failed.Lead()
	pad := ansi.StringWidth(mark)
	out := []string{palette.Bold(style.Danger, mark+title)}

	for line := range strings.SplitSeq(ansi.Wrap(clean, max(1, width-pad), ""), "\n") {
		out = append(out, strings.Repeat(" ", pad)+palette.Fg(style.Text, line))
	}

	return out
}

// Loading is the one spinner and label for a screen that is waiting.
func Loading(palette style.Palette, spinner, label string) string {
	return palette.Fg(style.Accent, spinner) + " " + palette.Fg(style.TextMuted, label)
}

// ToastMark is the glyph and the colour of a notice's level ("info", "note", "warning" or "error").
func ToastMark(level string) (string, style.Token) {
	switch level {
	case "warning":
		return icon.Warning.String(), style.Warning
	case "error":
		return icon.Failed.String(), style.Danger
	case "note":
		return icon.Info.String(), style.Info
	default:
		return icon.Done.String(), style.Success
	}
}
