package subagent

import (
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
)

// names joins the modes' names with commas.
func names(modes []mode.Mode) string {
	out := make([]string, len(modes))

	for i, md := range modes {
		out[i] = md.Name
	}

	return strings.Join(out, ", ")
}

// summarize is the prompt's first six words, as a description.
func summarize(prompt string) string {
	words := strings.Fields(prompt)
	if len(words) > summaryWords {
		words = words[:summaryWords]
	}

	return strings.Join(words, " ")
}

// first is the first value not blank.
func first(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}

	return ""
}

// first0 is the first positive value, else 0.
func first0(values ...int) int {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}

	return 0
}

// pick is the call's value, else the mode's, else fallback.
func pick(call, fromMode *bool, fallback bool) bool {
	switch {
	case call != nil:
		return *call
	case fromMode != nil:
		return *fromMode
	default:
		return fallback
	}
}
