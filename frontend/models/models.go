// Package models is the list of models and thinking levels the model overlay offers, in the order it shows them.
package models

import (
	"cmp"
	"slices"
	"strings"
)

// Model is one model PiG can use. Reasoning reports a model that thinks, so the thinking levels apply to it.
type Model struct {
	Provider  string `json:"provider"`
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Reasoning bool   `json:"reasoning,omitempty"`
}

// Spec is `provider/id`, the form the model command takes.
func (m Model) Spec() string { return m.Provider + "/" + m.ID }

// Title is the name shown for the model: its display name, else its id.
func (m Model) Title() string { return cmp.Or(m.Name, m.ID) }

// List is what the `crush` extension writes to the live file about models. Every field may be missing.
type List struct {
	// Current is the spec of the model in use, Thinking its thinking level.
	Current  string `json:"current,omitempty"`
	Thinking string `json:"thinking,omitempty"`
	// Levels are the thinking levels the current model takes, from the lowest.
	Levels    []string `json:"levels,omitempty"`
	Available []Model  `json:"available,omitempty"`
	// Pinned are specs shown before the others, under a dim `pinned` tag. The extension does not write any yet.
	Pinned []string `json:"pinned,omitempty"`
}

// Entry is one row of the overlay: the value a choice sends, and how the row reads.
type Entry struct {
	Value   string
	Title   string
	Detail  string // the provider, dim
	Tag     string // `pinned`, dim
	Current bool
}

// PinnedTag is the tag of a pinned model.
const PinnedTag = "pinned"

// Entries lists the models whose name, id or provider contains every word of query, case-insensitively: pinned ones
// first, then by provider and name.
func (l List) Entries(query string) []Entry {
	words := strings.Fields(strings.ToLower(query))
	entries := make([]Entry, 0, len(l.Available))

	for _, m := range l.Available {
		haystack := strings.ToLower(m.Title() + " " + m.ID + " " + m.Provider)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(haystack, w) }) {
			entries = append(entries, l.entry(m))
		}
	}

	slices.SortStableFunc(entries, func(a, b Entry) int {
		if c := cmp.Compare(rank(a), rank(b)); c != 0 {
			return c
		}

		if c := cmp.Compare(a.Detail, b.Detail); c != 0 {
			return c
		}

		return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})

	return entries
}

func rank(e Entry) int {
	if e.Tag == PinnedTag {
		return 0
	}

	return 1
}

// LevelEntries lists the thinking levels that contain query, in the order the list has them; the current one is
// marked. A model that does not reason has none.
func (l List) LevelEntries(query string) []Entry {
	var entries []Entry

	query = strings.ToLower(strings.TrimSpace(query))

	for _, level := range l.Levels {
		if strings.Contains(level, query) {
			entries = append(entries, Entry{Value: level, Title: Capitalise(level), Current: level == l.Thinking})
		}
	}

	return entries
}

func (l List) entry(m Model) Entry {
	e := Entry{Value: m.Spec(), Title: m.Title(), Detail: m.Provider, Current: m.Spec() == l.Current}
	if slices.Contains(l.Pinned, m.Spec()) {
		e.Tag = PinnedTag
	}

	return e
}

// Capitalise is a level as Crush writes it: `X-High` for `xhigh`, a capital first letter otherwise.
func Capitalise(level string) string {
	if level == "xhigh" {
		return "X-High"
	}

	if level == "" {
		return ""
	}

	return strings.ToUpper(level[:1]) + level[1:]
}

// Targets a click on the model or the thinking level of the help row opens an overlay for.
const (
	PickModel    = "model"
	PickThinking = "thinking"
)
