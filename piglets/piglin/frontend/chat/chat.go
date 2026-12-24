// Package chat paints the transcript: a top-anchored list of messages, thinking boxes and tool cards.
package chat

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

// entry is one node of the transcript with its rendering at the width it was last drawn at.
type entry struct {
	id    string
	node  fe.Node
	width int
	lines []string
	// clicks are the rows of lines that toggle the entry when clicked.
	clicks []int
	// footer is the figures under a prompt's last reply, drawn for footerModel; drawing lines drops it.
	footer      []string
	footerModel Model
}

// Chat is the transcript. The zero value is ready. Guarded by the session's lock.
type Chat struct {
	welcoming              bool              // the last render drew the welcome, nothing else
	work                   map[string]string // the background work by ID, for the cards that started it
	entries                []entry
	expanded               map[string]bool
	startupOver            bool            // FinishStartup ran; notices mounted from now on draw
	banners                map[string]bool // ids of the notices mounted during startup, which stay hidden
	palette                style.Palette
	adopter                style.Adopter
	md                     style.Markdown
	footer                 fe.Footer
	models                 map[string]Model // the model of each turn, by entry id
	attempts               map[string]int   // failed turns in a row up to this one, by entry id
	noModel                bool             // no provider offers a model, so the empty chat says how to get one
	working                string           // the indicator row under the last message while PiG works, "" when idle
	waitingFor             string           // the tool whose running call waits on the user's answer, "" when none does
	view                   viewport
	hover                  string // id of the entry under the pointer
	toolRows, thinkingRows int    // rows a card and a thinking box show collapsed; 0 is the default
	look                   Look
	levels                 map[string]int // compact tool cards the user stepped, by entry id
	spinner                string         // glyph of a running tool call
	idle                   bool           // the agent neither works nor waits, so a call without a result was cut off

	total, height int      // size of the last render, which scrolling needs
	top           int      // first row drawn by the last render
	targets       []string // per row of the whole list: the entry a click there toggles, or ""
}
