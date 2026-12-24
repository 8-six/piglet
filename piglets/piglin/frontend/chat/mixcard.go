package chat

// Tool cards: a glyph for the status, the call, and its result indented under it.

import (
	"cmp"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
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
	stateNote // a message for the agent, which has no outcome
)

// mixState is how the call went, read from the card and the background work it started.
func (c *Chat) mixState(card fe.ToolCard) cardState {
	if c.waits(card) {
		return stateWaiting
	}

	if _, denied := deniedReason(card); denied {
		return stateDenied
	}

	//exhaustive:ignore
	switch style.Status(c.mixCardStatus(card)).Token {
	case style.Success:
		return stateDone
	case style.Danger:
		return stateFailed
	case style.Warning:
		return stateWarned
	default:
		return stateRunning
	}
}

// stateWord is the word a card's header ends with, and its colour; "" for a call that worked, which needs none.
func (c *Chat) stateWord(card fe.ToolCard, state cardState) (word string, token style.Token) {
	//exhaustive:ignore
	switch state {
	case stateRunning:
		return "running", style.TextMuted
	case stateWaiting:
		return "waiting for you", style.Warning
	case stateDenied:
		return "denied", style.Danger
	case stateFailed:
		return cmp.Or(c.backgroundStatus(card), statusFailed), style.Danger
	case stateWarned:
		return c.mixCardStatus(card), style.Warning
	default: // a call that worked needs no word
	}

	return "", style.TextMuted
}

// cardFrame lays a card's rows out: the header after the status glyph, on the column of all text, and the body
// indented.
type cardFrame struct {
	p       style.Palette
	state   cardState
	spinner string // the glyph of a running call, painted
	width   int
}

// bodyIndent is the cells before a card's body.
const bodyIndent = 2 * mixPad

// inner is the cells the header gets.
func (f cardFrame) inner() int { return max(1, f.width-2*mixPad) }

// body is the cells a row of the body gets.
func (f cardFrame) body() int { return max(1, f.width-bodyIndent-mixPad) }

// text is the cells prose in the body wraps at.
func (f cardFrame) text() int { return min(f.body(), maxText) }

// mark is the glyph and the colour of the call's status.
func (f cardFrame) mark() (glyph string, token style.Token) {
	//exhaustive:ignore
	switch f.state {
	case stateDone:
		return icon.Done.String(), style.Success
	case stateFailed, stateDenied:
		return icon.Failed.String(), style.Danger
	case stateWaiting, stateWarned:
		return icon.Warning.String(), style.Warning
	case stateNote:
		return icon.Info.String(), style.Info
	default: // running
	}

	return icon.Running.String(), style.Accent
}

// head is the card's first row.
func (f cardFrame) head(content string) string {
	glyph, token := f.mark()

	mark := f.p.Fg(token, glyph)
	if f.state == stateRunning && f.spinner != "" {
		mark = f.spinner
	}

	return mark + " " + ansi.Truncate(content, f.inner(), style.Ellipsis)
}

// row is one row of the body, cut to the room it has.
func (f cardFrame) row(content string) string {
	return strings.Repeat(" ", bodyIndent) + ansi.Truncate(content, f.body(), style.Ellipsis)
}
