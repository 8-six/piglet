package chat

// The frame of a tool card in the mixed look (TRUFFLE_STYLE=mix), in the design TRUFFLE_CARDS picks: Pi's panel on the
// status background, one neutral panel for every card, or a rail in the status colour. No design draws a status
// glyph; a card says how it went in words. A prototype, not part of the shipped frontend.

import (
	"strings"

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

// cardFrame lays a card's rows out in its design.
type cardFrame struct {
	p      style.Palette
	design string
	state  cardState
	width  int
}

// inner is the cells a row's content gets.
func (f cardFrame) inner() int {
	if f.design == style.CardsRail {
		return max(1, f.width-railCells-mixPad)
	}

	return max(1, f.width-2*mixPad)
}

// bg is the panel's background: Pi's tool backgrounds by status, or the pending one for every card.
func (f cardFrame) bg() style.Token {
	if f.design == style.CardsPi {
		// The rest stay on the pending background.
		//exhaustive:ignore
		switch f.state {
		case stateDone:
			return style.ToolSuccessBg
		case stateFailed, stateDenied:
			return style.ToolErrorBg
		default: // the rest stay on the pending background
		}
	}

	return style.ToolPendingBg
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

// edge is what comes before a row's content: the margin on the panel, or the rail.
func (f cardFrame) edge() string {
	if f.design == style.CardsRail {
		return " " + f.p.Fg(f.rail(), style.FrameVertical) + " "
	}

	return f.p.Panel(f.bg(), strings.Repeat(" ", mixPad), mixPad)
}

// row is one row of content on the card, cut to the room it has.
func (f cardFrame) row(content string) string {
	content = ansi.Truncate(content, f.inner(), style.Ellipsis)
	if f.design == style.CardsRail {
		return f.edge() + content
	}

	return f.p.Panel(f.bg(), strings.Repeat(" ", mixPad)+content, f.width)
}

// own is a row that brings its own backgrounds, a zen diff row, between the card's margins.
func (f cardFrame) own(content string) string {
	if f.design == style.CardsRail {
		return f.edge() + content
	}

	return f.edge() + content + f.p.Panel(f.bg(), strings.Repeat(" ", mixPad), mixPad)
}

// blank is an empty row of the card.
func (f cardFrame) blank() string {
	if f.design == style.CardsRail {
		return strings.TrimRight(f.edge(), " ")
	}

	return f.p.Panel(f.bg(), "", f.width)
}
