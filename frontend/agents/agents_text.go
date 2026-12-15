package agents

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/pig-crush/frontend/modelpicker"
	"github.com/8-six/pig-crush/frontend/style"
)

// Plural is "1 run" or "2 runs".
func Plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}

// Duration is d as 45s, 3m12s or 1h05m.
func Duration(d time.Duration) string {
	d = d.Round(time.Second)

	switch {
	case d < time.Minute:
		return strconv.Itoa(int(d/time.Second)) + "s"
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d/time.Minute), int(d%time.Minute/time.Second))
	default:
		return fmt.Sprintf("%dh%02dm", int(d/time.Hour), int(d%time.Hour/time.Minute))
	}
}

const thousand = 1000

// Tokens is a token count as 512, 12.3k or 1.2M; "" for none.
func Tokens(n int) string {
	switch {
	case n <= 0:
		return ""
	case n >= thousand*thousand:
		return fmt.Sprintf("%.1fM", float64(n)/(thousand*thousand))
	case n >= thousand:
		return fmt.Sprintf("%.1fk", float64(n)/thousand)
	default:
		return strconv.Itoa(n)
	}
}

// ModelName is the model without its provider, "default" when the run inherits it, with the thinking level after a dot.
func ModelName(model, thinking string) string {
	if i := strings.LastIndex(model, "/"); i >= 0 {
		model = model[i+1:]
	}

	if model == "" {
		model = "default"
	}

	if thinking != "" && thinking != "off" {
		model += style.DetailSeparator + modelpicker.Capitalise(thinking)
	}

	return model
}
