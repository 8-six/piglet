// Package modelpicker is the list of models and thinking levels the model overlay offers, in the order it shows them.
package modelpicker

import (
	"cmp"
	"slices"
	"strings"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/style"
)

// Model is one model PiG can use. Reasoning reports a model that thinks, so the thinking levels apply to it.
type Model struct {
	Provider      string `json:"provider"`
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"`
	ProviderName  string `json:"providerName,omitempty"`
	ContextWindow int    `json:"contextWindow,omitempty"`
	Reasoning     bool   `json:"reasoning,omitempty"`
}

// Spec is `provider/id`, the form the model command takes.
func (m Model) Spec() string { return m.Provider + "/" + m.ID }

// Title is the name shown for the model: its display name, else its id.
func (m Model) Title() string { return cmp.Or(m.Name, m.ID) }

// List is what the `piglin-core` extension writes to the live file about models. Every field may be missing.
type List struct {
	// Current is the spec of the model in use, Thinking its thinking level.
	Current  string `json:"current,omitempty"`
	Default  string `json:"default,omitempty"`
	Thinking string `json:"thinking,omitempty"`
	// Levels are the thinking levels the current model takes, from the lowest.
	Levels    []string `json:"levels,omitempty"`
	Available []Model  `json:"available,omitempty"`
	// Partial says that Available has only the current model until [modellist.Ask] is answered.
	Partial bool `json:"partial,omitempty"`
	// Pinned are specs shown before the others, under a dim `pinned` tag. The frontend fills it from the settings file.
	Pinned []string `json:"pinned,omitempty"`
}

// Entry is one row of the overlay: the value a choice sends, and how the row reads.
type Entry struct {
	Value   string
	Title   string
	Detail  string // the provider, dim
	Tag     string // `pinned`, dim
	Current bool
	Default bool
	Header  bool
	// Fold is whether a header's rows show; a closed header takes the highlight.
	Fold dialog.Fold
	Info string
}

// Label reports a header that takes no highlight.
func (e Entry) Label() bool { return e.Header && e.Fold != dialog.FoldClosed }

// PinnedTag is the tag of a pinned model.
const PinnedTag = "pinned"

// Entries are the models matching query, pinned first.
func (l List) Entries(query string) []Entry {
	type scored struct {
		entry Entry
		score int
	}

	found := make([]scored, 0, len(l.Available))

	for _, m := range l.Available {
		score, ok := bestScore(query, m.Title(), m.ID, m.ProviderName+" "+m.Title(), m.Provider+" "+m.ID)
		if ok {
			found = append(found, scored{l.entry(m), score})
		}
	}

	best := map[string]int{} // the score of a provider's best match, all 0 without a query
	for _, f := range found {
		if at, ok := best[f.entry.Detail]; !ok || f.score > at {
			best[f.entry.Detail] = f.score
		}
	}

	slices.SortStableFunc(found, func(a, b scored) int {
		return cmp.Or(
			cmp.Compare(rank(a.entry), rank(b.entry)),
			cmp.Compare(best[b.entry.Detail], best[a.entry.Detail]),
			cmp.Compare(a.entry.Detail, b.entry.Detail),
			cmp.Compare(b.score, a.score),
			cmp.Compare(strings.ToLower(a.entry.Title), strings.ToLower(b.entry.Title)),
		)
	})

	entries := make([]Entry, len(found))
	for i, f := range found {
		entries[i] = f.entry
	}

	return entries
}

// bestScore is the best [dialog.Fuzzy] score of query over the texts, and false when none matches.
func bestScore(query string, texts ...string) (int, bool) {
	best, matched := 0, false

	for _, text := range texts {
		score, _, ok := dialog.Fuzzy(text, query)
		if ok && (!matched || score > best) {
			best, matched = score, true
		}
	}

	return best, matched
}

func rank(e Entry) int {
	if e.Tag == PinnedTag {
		return 0
	}

	return 1
}

// Neighbour is the model step places after the current one, wrapping.
func (l List) Neighbour(step int) (entry Entry, ok bool) {
	entries := l.Entries("")
	if len(entries) < 2 { //nolint:mnd // one model has no neighbour
		return Entry{}, false
	}

	at := slices.IndexFunc(entries, func(e Entry) bool { return e.Current })

	return entries[((at+step)%len(entries)+len(entries))%len(entries)], true
}

// LevelEntries lists the thinking levels that contain query, in the order the list has them; the current one is marked.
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
	e := Entry{
		Value: m.Spec(), Title: m.Title(), Detail: cmp.Or(m.ProviderName, m.Provider),
		Info: m.ID, Current: m.Spec() == l.Current, Default: m.Spec() == l.Default,
	}
	if m.ContextWindow > 0 {
		e.Info += " " + style.Short(m.ContextWindow)
	}

	if slices.Contains(l.Pinned, m.Spec()) {
		e.Tag = PinnedTag
	}

	return e
}

// Toggle returns names with name added at the end, or removed when it is there. The slice it was given is not changed.
func Toggle(names []string, name string) []string {
	if slices.Contains(names, name) {
		return slices.DeleteFunc(slices.Clone(names), func(s string) bool { return s == name })
	}

	return append(slices.Clone(names), name)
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

// Targets a click on the model or the thinking level of the composer's bottom border opens an overlay for.
const (
	PickModel    = "model"
	PickThinking = "thinking"
)
