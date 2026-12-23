// Package icon has the icons every screen draws, in the set the user picked. An icon is one cell wide, stands for one
// idea and is followed by a blank. In plain PiG nobody picks a set, and [None] applies.
package icon

import "sync/atomic"

// Icon is an idea that has a picture. Its glyph depends on the set in use.
type Icon int

// Marks tell a state or a place. Every set has a glyph for them.
const (
	Done     Icon = iota // finished, ready, on
	Failed               // failed, denied, an error
	Warning              // stopped, blocked, needs a look
	Running              // in progress
	Current              // the one in use
	Pending              // not started, off
	Cursor               // the selected row
	Open                 // a group that shows its rows
	Closed               // a group that hides its rows
	Pinned               // kept at the top
	Unpinned             // can be pinned
	Checked              // a chosen option of several
	Empty                // an option that is not chosen
	Ahead                // commits to push
	Behind               // commits to pull
	Prompt               // what the user said

	// Pictures name a kind of thing that a word beside them names too. Only [Nerd] has them: a letter-like sign before
	// a word reads as a part of it.

	Branch
	Folder
	Model
	Shell
	Read
	Edit
	Search
	Web
	Agent
	Todo
	Question
	Skill
	Image
	Tool // any other tool

	count
)

// Names of the sets, as the settings file has them.
const (
	Nerd  = "nerd"  // pictures of Nerd Fonts, which the terminal's font must have; most marks are those of None
	ASCII = "ascii" // no pictures; the marks are printable ASCII
	None  = "none"  // no pictures; the marks are plain typography
)

// Sets are the names of the sets, the default first.
func Sets() []string { return []string{Nerd, ASCII, None} }

// glyphs is one icon in every set.
type glyphs struct{ nerd, ascii, none string }

// inUse is the set of this process, [None] until someone picks one.
//
//nolint:gochecknoglobals // the frontend picks it for the extensions, which share its process
var inUse atomic.Value

// Use picks the set of the process by name; an unknown name is [None].
func Use(set string) { inUse.Store(set) }

// Set is the name of the set in use.
func Set() string {
	if set, ok := inUse.Load().(string); ok && (set == Nerd || set == ASCII) {
		return set
	}

	return None
}

// String is the icon's glyph, "" for a picture that the set leaves out.
func (i Icon) String() string {
	switch Set() {
	case Nerd:
		return table[i].nerd
	case ASCII:
		return table[i].ascii
	default:
		return table[i].none
	}
}

// Lead is the glyph and the blank that parts it from the text after it, "" for a picture that the set leaves out.
func (i Icon) Lead() string {
	if glyph := i.String(); glyph != "" {
		return glyph + " "
	}

	return ""
}

//nolint:gochecknoglobals // a constant table
var table = [count]glyphs{
	Done:     {"✓", "+", "✓"},
	Failed:   {"×", "x", "×"},
	Warning:  {"\uf071", "!", "!"}, // nf-fa-warning
	Running:  {"⋯", "~", "⋯"},
	Current:  {"●", "*", "●"},
	Pending:  {"◦", "-", "◦"},
	Cursor:   {"→", ">", "→"},
	Open:     {"▾", "v", "▾"},
	Closed:   {"▸", ">", "▸"},
	Pinned:   {"✦", "*", "✦"},
	Unpinned: {"✧", ".", "✧"},
	Checked:  {"\uf046", "x", "☑"}, // nf-fa-check_square_o
	Empty:    {"\uf096", "_", "☐"}, // nf-fa-square_o
	Ahead:    {"⇡", "^", "⇡"},
	Behind:   {"⇣", "v", "⇣"},
	Prompt:   {"›", ">", "›"},

	Branch:   {"\ue0a0", "", ""},     // nf-pl-branch
	Folder:   {"\uf07b", "", ""},     // nf-fa-folder
	Model:    {"\U000f06a9", "", ""}, // nf-md-robot
	Shell:    {"\uf120", "", ""},     // nf-fa-terminal
	Read:     {"\uf15c", "", ""},     // nf-fa-file_text
	Edit:     {"\uf040", "", ""},     // nf-fa-pencil
	Search:   {"\uf002", "", ""},     // nf-fa-search
	Web:      {"\uf0ac", "", ""},     // nf-fa-globe
	Agent:    {"\uf0c0", "", ""},     // nf-fa-users
	Todo:     {"\uf0ae", "", ""},     // nf-fa-tasks
	Question: {"\uf059", "", ""},     // nf-fa-question_circle
	Skill:    {"\uf0e7", "", ""},     // nf-fa-bolt
	Image:    {"\uf03e", "", ""},     // nf-fa-image
	Tool:     {"\uf0ad", "", ""},     // nf-fa-wrench
}
