// The pure parts of mouse handling: SGR reports, multi-click and wheel timing, and selection geometry over rendered
// rows.

package frontend

import (
	"strconv"
	"strings"
)

// mouseKind is what a mouseReport says happened.
type mouseKind int

// Report kinds.
const (
	mousePress mouseKind = iota
	mouseRelease
	mouseMove // motion with no button down
	mouseDrag // motion with a button down
	mouseWheel
)

// Buttons, as the terminal numbers them.
const (
	mouseLeft = iota
	mouseMiddle
	mouseRight
	mouseNone
)

const (
	mousePrefix = "\x1b[<"

	mouseMaskButton = 3
	mouseBitShift   = 4
	mouseBitAlt     = 8
	mouseBitCtrl    = 16
	mouseBitMotion  = 32
	mouseBitWheel   = 64
	mouseBitExtra   = 128 // buttons 8 to 11, such as back and forward
	mouseFields     = 3   // button, column, row
)

// mouseEvent is one SGR mouse mouseReport. X and Y count from 0.
type mouseEvent struct {
	Kind       mouseKind
	Button     int
	X, Y       int
	Delta      int // mouseWheel only: -1 up, 1 down, 0 for a horizontal turn
	Shift, Alt bool
	Ctrl       bool
}

// mouseIsMouse reports whether data is an SGR mouse mouseReport, however damaged.
func mouseIsMouse(data string) bool {
	return strings.HasPrefix(data, mousePrefix)
}

// mouseParse reads every SGR mouseReport in data (a terminal may batch several) and reports whether data was mouse
// input at all; a damaged mouseReport is skipped.
func mouseParse(data string) ([]mouseEvent, bool) {
	if !mouseIsMouse(data) {
		return nil, false
	}

	var events []mouseEvent

	for data != "" {
		data = strings.TrimPrefix(data, mousePrefix)

		end := strings.IndexAny(data, "Mm")
		if end < 0 {
			break
		}

		if event, ok := mouseReport(data[:end], data[end] == 'm'); ok {
			events = append(events, event)
		}

		data = data[end+1:]
		if !mouseIsMouse(data) {
			break
		}
	}

	return events, true
}

func mouseReport(body string, released bool) (mouseEvent, bool) {
	parts := strings.Split(body, ";")
	if len(parts) != mouseFields {
		return mouseEvent{}, false
	}

	var numbers [mouseFields]int

	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return mouseEvent{}, false
		}

		numbers[i] = n
	}

	code := numbers[0]
	if code&mouseBitExtra != 0 {
		return mouseEvent{}, false
	}

	event := mouseEvent{
		Button: code & mouseMaskButton,
		X:      max(0, numbers[1]-1),
		Y:      max(0, numbers[2]-1),
		Shift:  code&mouseBitShift != 0,
		Alt:    code&mouseBitAlt != 0,
		Ctrl:   code&mouseBitCtrl != 0,
	}

	if code&mouseBitWheel != 0 {
		event.Kind, event.Button, event.Delta = mouseWheel, mouseNone, mouseWheelDelta(code&mouseMaskButton)

		return event, true
	}

	event.Kind = mouseKindOf(code&mouseBitMotion != 0, event.Button, released)

	return event, true
}

func mouseWheelDelta(button int) int {
	switch button {
	case mouseLeft:
		return -1
	case mouseMiddle:
		return 1
	default:
		return 0
	}
}

func mouseKindOf(motion bool, button int, released bool) mouseKind {
	switch {
	case motion && button == mouseNone:
		return mouseMove
	case motion:
		return mouseDrag
	case released:
		return mouseRelease
	default:
		return mousePress
	}
}
