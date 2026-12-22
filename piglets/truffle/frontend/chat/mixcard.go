package chat

// The frame of a tool card: a rail in the colour of the call's status beside the card. A card draws no status glyph;
// it says how the call went in words.

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

// cardState is how a tool call went, as a card tells it.
type cardState int

const (
	stateRunning cardState = iota // the call, or the work it started, still runs
	stateDone
	stateFailed
	stateWarned // dismissed, cancelled or blocked
	stateWaiting
	stateDenied
)

// railCells is the width of a rail card's left edge: a blank, the rail and a blank.
const railCells = 3

// mixState is how the call went, read from the card and the background work it started.
func (c *Chat) mixState(card fe.ToolCard) cardState {
	if c.waits(card) {
		return stateWaiting
	}

	if _, denied := deniedReason(card); denied {
		return stateDenied
	}

	// A status maps to a few of the colours.
	//exhaustive:ignore
	switch style.Status(c.mixCardStatus(card)).Token {
	case style.Success:
		return stateDone
	case style.Error:
		return stateFailed
	case style.Warning:
		return stateWarned
	default:
		return stateRunning
	}
}

// stateWord is the word a card's header ends with, and its colour; "" for a call that worked, which needs none.
func (c *Chat) stateWord(card fe.ToolCard, state cardState) (word string, token style.Token) {
	// A call that worked needs no word.
	//exhaustive:ignore
	switch state {
	case stateRunning:
		return "running", style.Accent
	case stateWaiting:
		return "waiting for you", style.Warning
	case stateDenied:
		return "denied", style.Error
	case stateFailed:
		return "failed", style.Error
	case stateWarned:
		return c.mixCardStatus(card), style.Warning
	default: // a call that worked needs no word
	}

	return "", style.TextMuted
}

// cardFrame lays a card's rows out behind a rail in the colour of the call's status.
type cardFrame struct {
	p     style.Palette
	state cardState
	width int
}

// inner is the cells a row's content gets.
func (f cardFrame) inner() int {
	return max(1, f.width-railCells-mixPad)
}

// rail is the rail's colour: the status of the call.
func (f cardFrame) rail() style.Token {
	// A running call takes the accent.
	//exhaustive:ignore
	switch f.state {
	case stateDone:
		return style.Success
	case stateFailed, stateDenied:
		return style.Error
	case stateWaiting, stateWarned:
		return style.Warning
	default: // running
	}

	return style.Accent
}

// row is one row of content on the card behind the rail, cut to the room it has.
func (f cardFrame) row(content string) string {
	return " " + f.p.Fg(f.rail(), style.FrameVertical) + " " + ansi.Truncate(content, f.inner(), style.Ellipsis)
}
