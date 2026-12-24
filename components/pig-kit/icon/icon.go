// Package icon has the icons every screen draws, in the set the user picked. An icon is one cell wide, stands for one
// idea and is followed by a blank. In plain PiG nobody picks a set, and [Unicode] applies.
package icon

import (
	"slices"
	"sync/atomic"
)

// Icon is an idea that has a picture. Its glyph depends on the set in use.
type Icon int

// Marks tell a state or a place. Every set has a glyph for them.
const (
	Done      Icon = iota // finished, ready, on
	Failed                // failed, denied, an error
	Warning               // stopped, blocked, needs a look
	Info                  // a note
	Running               // in progress, where nothing moves
	Current               // the one in use
	Pending               // not started, off
	Cursor                // the focus bar, on the left edge of what has the keys
	Open                  // a group that shows its rows
	Closed                // a group that hides its rows
	Pinned                // kept at the top
	Unpinned              // can be pinned
	Ahead                 // commits to push
	Behind                // commits to pull
	Prompt                // before what the user types or typed
	Checked               // marked
	Unchecked             // can be marked

	// Pictures name a kind of thing that a word beside them names too: a place, work that runs, a file. Only [Nerd]
	// has them: a letter-like sign before a word reads as a part of it.

	Branch
	Folder
	Shell
	Agent
	Todo
	Skill
	Image

	count
)

// Names of the sets, as the settings file has them.
const (
	Unicode = "unicode" // plain typography, which any font has
	Nerd    = "nerd"    // Unicode with pictures of Nerd Fonts, which the terminal's font must have
	ASCII   = "ascii"   // for a terminal without Unicode
	None    = "none"    // no pictures; the same marks as Unicode
)

// Sets are the names of the sets, the default first.
func Sets() []string { return []string{Unicode, Nerd, ASCII, None} }

// glyphs is one icon in every set. A mark has no glyph of its own in Nerd Fonts.
type glyphs struct{ unicode, ascii, nerd string }

// inUse is the set of this process, [Unicode] until someone picks one.
//
//nolint:gochecknoglobals // the frontend picks it for the extensions, which share its process
var inUse atomic.Value

// Use picks the set of the process by name; an unknown name is [Unicode].
func Use(set string) { inUse.Store(set) }

// Set is the name of the set in use.
func Set() string {
	if set, ok := inUse.Load().(string); ok && slices.Contains(Sets(), set) {
		return set
	}

	return Unicode
}

// String is the icon's glyph, "" for a picture that the set leaves out.
func (i Icon) String() string {
	glyph := table[i]

	switch set := Set(); {
	case set == ASCII:
		return glyph.ascii
	case set == Nerd && glyph.nerd != "":
		return glyph.nerd
	default:
		return glyph.unicode
	}
}

// Lead is the glyph and the blank that parts it from the text after it, "" for a picture that the set leaves out.
func (i Icon) Lead() string {
	if glyph := i.String(); glyph != "" {
		return glyph + " "
	}

	return ""
}

// Spinner is the frame of the busy sign at tick.
func Spinner(tick int) string {
	frames := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
	if Set() == ASCII {
		frames = []rune(`|/-\`)
	}

	return string(frames[tick%len(frames)])
}

//nolint:gochecknoglobals // a constant table
var table = [count]glyphs{
	Done:      {unicode: "✓", ascii: "+"},
	Failed:    {unicode: "✗", ascii: "x"},
	Warning:   {unicode: "▲", ascii: "!"},
	Info:      {unicode: "◆", ascii: "i"},
	Running:   {unicode: "⋯", ascii: "~"},
	Current:   {unicode: "●", ascii: "*"},
	Pending:   {unicode: "○", ascii: "-"},
	Cursor:    {unicode: "▌", ascii: "|"},
	Open:      {unicode: "▾", ascii: "v"},
	Closed:    {unicode: "▸", ascii: ">"},
	Pinned:    {unicode: "✦", ascii: "*"},
	Unpinned:  {unicode: "✧", ascii: "."},
	Ahead:     {unicode: "↑", ascii: "^"},
	Behind:    {unicode: "↓", ascii: "v"},
	Prompt:    {unicode: "›", ascii: ">"},
	Checked:   {unicode: "■", ascii: "[x]"},
	Unchecked: {unicode: "□", ascii: "[ ]"},

	Branch: {nerd: "\ue0a0"}, // nf-pl-branch
	Folder: {nerd: "\uf07b"}, // nf-fa-folder
	Shell:  {nerd: "\uf120"}, // nf-fa-terminal
	Agent:  {nerd: "\uf0c0"}, // nf-fa-users
	Todo:   {nerd: "\uf0ae"}, // nf-fa-tasks
	Skill:  {nerd: "\uf0e7"}, // nf-fa-bolt
	Image:  {nerd: "\uf03e"}, // nf-fa-image
}
