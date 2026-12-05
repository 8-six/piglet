// Package mouse holds the pure parts of mouse handling: SGR reports, multi-click and wheel timing, and selection
// geometry over rendered rows.
package mouse

import (
	"strconv"
	"strings"
)

// Kind is what a report says happened.
type Kind int

// Report kinds.
const (
	Press Kind = iota
	Release
	Move // motion with no button down
	Drag // motion with a button down
	Wheel
)

// Buttons, as the terminal numbers them.
const (
	Left = iota
	Middle
	Right
	None
)

const (
	prefix = "\x1b[<"

	maskButton = 3
	bitShift   = 4
	bitAlt     = 8
	bitCtrl    = 16
	bitMotion  = 32
	bitWheel   = 64
	fields     = 3 // button, column, row
)

// Event is one SGR mouse report. X and Y count from 0.
type Event struct {
	Kind       Kind
	Button     int
	X, Y       int
	Delta      int // Wheel only: -1 up, 1 down, 0 for a horizontal turn
	Shift, Alt bool
	Ctrl       bool
}

// IsMouse reports whether data is an SGR mouse report, however damaged.
func IsMouse(data string) bool {
	return strings.HasPrefix(data, prefix)
}

// Parse reads every SGR report in data (a terminal may batch several) and reports whether data was mouse input at all;
// a damaged report is skipped.
func Parse(data string) ([]Event, bool) {
	if !IsMouse(data) {
		return nil, false
	}

	var events []Event

	for data != "" {
		data = strings.TrimPrefix(data, prefix)

		end := strings.IndexAny(data, "Mm")
		if end < 0 {
			break
		}

		if event, ok := report(data[:end], data[end] == 'm'); ok {
			events = append(events, event)
		}

		data = data[end+1:]
		if !IsMouse(data) {
			break
		}
	}

	return events, true
}

func report(body string, released bool) (Event, bool) {
	parts := strings.Split(body, ";")
	if len(parts) != fields {
		return Event{}, false
	}

	var numbers [fields]int

	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return Event{}, false
		}

		numbers[i] = n
	}

	code := numbers[0]
	event := Event{
		Button: code & maskButton,
		X:      max(0, numbers[1]-1),
		Y:      max(0, numbers[2]-1),
		Shift:  code&bitShift != 0,
		Alt:    code&bitAlt != 0,
		Ctrl:   code&bitCtrl != 0,
	}

	if code&bitWheel != 0 {
		event.Kind, event.Button, event.Delta = Wheel, None, wheelDelta(code&maskButton)

		return event, true
	}

	event.Kind = kindOf(code&bitMotion != 0, event.Button, released)

	return event, true
}

func wheelDelta(button int) int {
	switch button {
	case Left:
		return -1
	case Middle:
		return 1
	default:
		return 0
	}
}

func kindOf(motion bool, button int, released bool) Kind {
	switch {
	case motion && button == None:
		return Move
	case motion:
		return Drag
	case released:
		return Release
	default:
		return Press
	}
}
