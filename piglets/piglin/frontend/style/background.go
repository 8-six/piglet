package style

import (
	"regexp"
	"strconv"
	"strings"
)

// backgroundReply is a terminal's answer to OSC 11.
var backgroundReply = regexp.MustCompile(`^\x1b\]11;([^\x07\x1b]*)(?:\x07|\x1b\\)$`)

// ParseBackground reads the background in a terminal's answer to OSC 11 as "#rrggbb".
func ParseBackground(reply string) (string, bool) {
	m := backgroundReply.FindStringSubmatch(reply)
	if m == nil {
		return "", false
	}

	if rgb, ok := parseHex(m[1]); ok {
		return hexOfRGB(rgb), true
	}

	_, digits, found := strings.Cut(m[1], ":") // "rgb:1a1a/1b1b/2626" or "rgba:…/ffff"
	channels := strings.Split(digits, "/")

	const colors = 3

	if !found || len(channels) < colors {
		return "", false
	}

	var rgb [3]int

	for i := range rgb {
		const hex, bits = 16, 16

		value, err := strconv.ParseUint(channels[i], hex, bits)
		if err != nil {
			return "", false
		}

		highest := 1<<(4*len(channels[i])) - 1 //nolint:mnd // four bits to a digit
		rgb[i] = (int(value)*255 + highest/2) / highest
	}

	return hexOfRGB(rgb), true
}

// IsColor reports whether value is a colour as "#rrggbb".
func IsColor(value string) bool {
	_, ok := parseHex(value)

	return ok
}
