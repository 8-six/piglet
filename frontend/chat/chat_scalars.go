package chat

import (
	"fmt"
	"strconv"
	"strings"
)

func scalar(value any) string {
	if value == nil {
		return ""
	}

	text := fmt.Sprint(value)

	return strings.Join(strings.Fields(text), " ")
}

// scalarRaw is a string argument as it is, with its line breaks.
func scalarRaw(value any) string {
	text, _ := value.(string)

	return text
}

func number(value any) (int, bool) {
	n, ok := value.(float64)

	return int(n), ok
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return strconv.Itoa(n) + " " + many
}

// countLines counts the lines of text, blank ones included; a final line break does not start another line.
func countLines(text string) int {
	if text == "" {
		return 0
	}

	return strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1
}
