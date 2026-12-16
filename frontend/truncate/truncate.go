// Package truncate holds Crush's width-aware truncation helpers. Every cut is measured in terminal cells, marks what
// it removed with an ellipsis, and preserves ANSI styling in the surviving pieces.
package truncate

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	ellipsis = style.Ellipsis
	idLength = 8
	halves   = 2
	minPath  = 2
)

// End cuts s to width cells, adding an ellipsis when content is removed. A nil width (negative) yields "".
func End(s string, width int) string {
	if width <= 0 {
		return ""
	}

	return ansi.Truncate(s, width, ellipsis)
}

// Middle keeps the start and end of s around an ellipsis when it is wider than width cells. Short input is unchanged.
func Middle(s string, width int) string {
	if width <= 0 {
		return ""
	}

	total := ansi.StringWidth(s)
	if total <= width {
		return s
	}

	if width == 1 {
		return ellipsis
	}

	left := (width - 1) / halves
	right := width - 1 - left
	head := ansi.Truncate(s, left, "")
	tail := ansi.TruncateLeft(s, total-right, "")

	return head + ellipsis + tail
}

// Path middle-truncates a path while keeping its leading directory and final segment when they fit, so /tmp/…/work
// still says where and what. Narrower widths fall back to [Middle].
func Path(path string, width int) string {
	if width <= 0 {
		return ""
	}

	if ansi.StringWidth(path) <= width {
		return path
	}

	clean := strings.ReplaceAll(path, "\\", "/")

	root := ""
	if strings.HasPrefix(clean, "~/") {
		root = "~/"
		clean = strings.TrimPrefix(clean, root)
	} else if strings.HasPrefix(clean, "/") {
		root = "/"
		clean = strings.TrimPrefix(clean, root)
	}

	parts := strings.Split(clean, "/")
	if len(parts) < minPath {
		return Middle(path, width)
	}

	last := parts[len(parts)-1]
	if root != "" {
		candidate := root + parts[0] + "/" + ellipsis + "/" + last
		if ansi.StringWidth(candidate) <= width {
			return candidate
		}
	}

	if root == "~/" {
		candidate := root + ellipsis + "/" + last
		if ansi.StringWidth(candidate) <= width {
			return candidate
		}
	}

	candidate := ellipsis + "/" + last
	if ansi.StringWidth(candidate) <= width {
		return candidate
	}

	return Middle(path, width)
}

// ID shortens a tool or job identifier to eight characters with an ellipsis when it is longer.
func ID(id string) string {
	if len(id) <= idLength {
		return id
	}

	return End(id, idLength)
}

// Fit cuts plain or styled text to width without adding an ellipsis, as layout clipping does.
func Fit(s string, width int) string {
	if width <= 0 {
		return ""
	}

	return ansi.Truncate(s, width, "")
}
