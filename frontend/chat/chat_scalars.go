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
	text, _ := value.(string) //nolint:revive // other types are not content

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

// countLines counts the non-empty lines of text.
func countLines(text string) int {
	count := 0

	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}

	return count
}
