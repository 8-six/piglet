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

// Empty is the empty-state block: a title in TextMuted and one hint line in TextSubtle, wrapped to width.
func Empty(palette style.Palette, title, hint string, width int) []string {
	width = max(1, width)

	out := []string{palette.Bold(style.TextMuted, ansi.Truncate(title, width, style.Ellipsis))}
	if hint != "" {
		for line := range strings.SplitSeq(ansi.Wrap(hint, width, ""), "\n") {
			out = append(out, palette.Fg(style.TextSubtle, line))
		}
	}

	return out
}

// Error is the error block: a red bar and title, then the wrapped message with any raw tool-error prefix removed.
func Error(palette style.Palette, title, message string, width int) []string {
	width = max(1, width)

	clean := CleanError(message)
	if clean == "" {
		clean = "Something went wrong."
	}

	const errorPad = 2

	bar := palette.Fg(style.Error, style.BorderThin)
	bodyWidth := max(1, width-errorPad)
	out := []string{bar + " " + palette.Bold(style.Error, title)}

	for line := range strings.SplitSeq(clean, "\n") {
		if strings.TrimSpace(line) == "" {
			out = append(out, bar+" ")

			continue
		}

		for row := range strings.SplitSeq(ansi.Wrap(line, bodyWidth, ""), "\n") {
			out = append(out, bar+" "+palette.Fg(style.Error, row))
		}
	}

	return out
}

// Loading is the one spinner and label for a screen that is waiting.
func Loading(palette style.Palette, spinner, label string) string {
	return palette.Fg(style.Info, spinner) + " " + palette.Fg(style.TextMuted, label)
}

// Toast renders the icon and message of a toast by level: success ✓, warning !, error ×, info ✓, note •.
func Toast(palette style.Palette, message, level string, width int) string {
	glyph, token := StatusForToast(level)
	text := glyph + " " + message

	if width > 0 {
		text = ansi.Truncate(text, width, style.Ellipsis)
	}

	return " " + palette.Bold(token, glyph) + " " + palette.Fg(token, strings.TrimPrefix(text, glyph+" ")) + " "
}

// StatusForToast returns the icon and token for a toast level ("info", "note", "warning" or "error").
func StatusForToast(level string) (string, style.Token) {
	switch level {
	case "warning":
		return icon.Warning.String(), style.Warning
	case "error":
		return icon.Failed.String(), style.Error
	case "note":
		return style.Bullet, style.TextMuted
	default:
		return icon.Done.String(), style.Success
	}
}
