package settings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Kind is how a setting is edited.
type Kind int

// The kinds of setting.
const (
	Bool   Kind = iota // toggles
	Enum               // cycles through Choices
	Number             // steps by Step between Min and Max, or is typed
	Text               // is typed
)

const (
	valueTrue  = "true"
	valueFalse = "false"

	maxGitSeconds = 3600
)

// Spec describes one setting of the file: how it reads, validates and changes.
type Spec struct {
	ID, Label, Help string
	Kind            Kind
	Choices         []string           // Enum
	Min, Max        int                // Number
	Step            int                // Number, at least 1
	Steps           []int              // Number, fixed values Next steps through and wraps around; empty means Step
	Unit            string             // Number, shown after the value
	Unset           string             // how an empty value shows
	Default         string             // the value the setting has when the file leaves it out
	check           func(string) error // Text, nil for any text
	get             func(Settings) string
	set             func(*Settings, string) // takes a validated value, the default clearing the key
}

// valueError is a value a setting does not accept, worded for the dialog.
type valueError string

func (e valueError) Error() string { return string(e) }

// Value is the setting's value as shown, without the unit.
func (sp Spec) Value(cur Settings) string { return sp.get(cur) }

// Shown is Value with its unit, or Unset for an empty one.
func (sp Spec) Shown(cur Settings) string {
	value := sp.get(cur)
	if sp.Kind == Bool {
		if value == valueTrue {
			return "on"
		}

		return "off"
	}

	if sp.Kind == Number && strings.TrimSpace(sp.Unit) != "" {
		return value + " " + strings.TrimSpace(sp.Unit)
	}

	if value == "" {
		return sp.Unset
	}

	return value + sp.Unit
}

// IsDefault reports that the setting has its default value.
func (sp Spec) IsDefault(cur Settings) bool { return sp.get(cur) == sp.Default }

// Validate checks value for the setting's kind and returns it in its canonical form.
func (sp Spec) Validate(value string) (string, error) {
	value = strings.TrimSpace(value)

	switch sp.Kind {
	case Bool:
		if value != valueTrue && value != valueFalse {
			return "", valueError(sp.Label + " must be true or false")
		}
	case Enum:
		if !slices.Contains(sp.Choices, value) {
			return "", valueError(sp.Label + " must be one of " + strings.Join(sp.Choices, ", "))
		}
	case Number:
		return sp.validateNumber(value)
	case Text:
		if value == "" {
			return sp.Default, nil
		}

		if sp.check != nil {
			return value, sp.check(value)
		}
	default:
	}

	return value, nil
}

// Apply validates value and sets it on cur.
func (sp Spec) Apply(cur *Settings, value string) error {
	value, err := sp.Validate(value)
	if err != nil {
		return err
	}

	sp.set(cur, value)

	return nil
}

// Reset gives the setting its default.
func (sp Spec) Reset(cur *Settings) { sp.set(cur, sp.Default) }

// Next steps cur by dir (-1 or 1); enums and Steps wrap.
func (sp Spec) Next(cur Settings, dir int) string {
	value := sp.get(cur)

	switch sp.Kind { //nolint:exhaustive // a text has no steps
	case Bool:
		if value == valueTrue {
			return valueFalse
		}

		return valueTrue
	case Enum:
		at := max(slices.Index(sp.Choices, value), 0)

		return sp.Choices[(at+dir+len(sp.Choices))%len(sp.Choices)]
	case Number:
		n, _ := strconv.Atoi(value) // a malformed count stays 0

		if len(sp.Steps) > 0 {
			return strconv.Itoa(stepList(sp.Steps, n, dir))
		}

		return strconv.Itoa(min(max(n+dir*max(sp.Step, 1), sp.Min), sp.Max))
	default:
		return value
	}
}

// stepList is the first step past cur in dir, wrapping around at the ends of steps.
func stepList(steps []int, cur, dir int) int {
	if dir < 0 {
		for _, step := range slices.Backward(steps) {
			if step < cur {
				return step
			}
		}

		return steps[len(steps)-1]
	}

	for _, step := range steps {
		if step > cur {
			return step
		}
	}

	return steps[0]
}

func (sp Spec) validateNumber(value string) (string, error) {
	n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(value, strings.TrimSpace(sp.Unit))))
	if err != nil || n < sp.Min || n > sp.Max {
		return "", valueError(fmt.Sprintf("%s must be a number from %d to %d", sp.Label, sp.Min, sp.Max))
	}

	return strconv.Itoa(n), nil
}
