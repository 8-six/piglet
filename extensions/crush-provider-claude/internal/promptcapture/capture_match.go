package promptcapture

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

// closestKnown returns the longest shared-prefix matches, best first.
func (c *Captures) closestKnown(systemPrompt string) []Match {
	shared := 0

	var matches []Match

	for _, key := range c.order {
		limit := min(len(key), len(systemPrompt))

		i := 0
		for i < limit && key[i] == systemPrompt[i] {
			i++
		}

		for i > 0 && i < limit && !utf8.RuneStart(key[i]) {
			i--
		}

		if i >= shared {
			if i > shared {
				shared = i
				matches = matches[:0]
			}

			matches = append(matches, Match{Key: key, FirstDivergent: utf16Len(key[:i]), Source: c.byKey[key].Source})
		}
	}

	return matches
}

//nolint:gocognit // port of the reference; its control flow stays comparable
func (c *Captures) findInheritedPrompts(systemPrompt, custom string) []InheritedPrompt {
	if custom == "" {
		return nil
	}

	type candidate struct {
		InheritedPrompt

		length int
	}

	var candidates []candidate

	for _, parent := range c.reachableCaptures() {
		key := parent.AssembledPrompt
		if key == systemPrompt || key == "" {
			continue
		}

		for from := 0; from <= len(custom); {
			i := strings.Index(custom[from:], key)
			if i < 0 {
				break
			}

			start := from + i
			candidates = append(candidates, candidate{InheritedPrompt{start, start + len(key), parent}, len(key)})
			from = start + len(key)
		}
	}

	// A grandchild contains both its parent's key and the grandparent key nested inside it. Keep the longest exact
	// non-overlapping matches.
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(b.length, a.length), cmp.Compare(a.Start, b.Start))
	})

	var selected []InheritedPrompt

	for _, cand := range candidates {
		overlaps := false

		for _, edge := range selected {
			if cand.Start < edge.End && cand.End > edge.Start {
				overlaps = true

				break
			}
		}

		if !overlaps {
			selected = append(selected, cand.InheritedPrompt)
		}
	}

	slices.SortStableFunc(selected, func(a, b InheritedPrompt) int { return cmp.Compare(a.Start, b.Start) })

	return selected
}

// reachableCaptures walks every retained capture and its ancestors, once each.
func (c *Captures) reachableCaptures() []*Capture {
	var result []*Capture

	seen := map[*Capture]bool{}

	var visit func(*Capture)

	visit = func(capture *Capture) {
		if seen[capture] {
			return
		}

		seen[capture] = true

		result = append(result, capture)
		for _, edge := range capture.Inherited {
			visit(edge.Parent)
		}
	}
	for _, key := range c.order {
		visit(c.byKey[key])
	}

	return result
}
