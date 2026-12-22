package promptcapture

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ResolveOrDerive returns the capture to project for one query.
func (c *Captures) ResolveOrDerive(systemPrompt string) (*Capture, error) {
	if systemPrompt == "" {
		//nolint:nilnil // nil means there is nothing to return, and the callers check for it
		return nil, nil
	}

	capture, diagnostic, err := c.resolveOrDerive(systemPrompt)
	if diagnostic != nil {
		// Outside c.mu: the callback may do slow I/O, or resolve and project itself.
		c.onDiagnose(*diagnostic)
	}

	return capture, err
}

//nolint:funlen,gocognit,revive // port of the reference; its control flow and names stay comparable
func (c *Captures) resolveOrDerive(systemPrompt string) (*Capture, *Diagnostic, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if exact, ok := c.byKey[systemPrompt]; ok {
		c.touch(systemPrompt, exact)

		return exact, nil, nil
	}

	// A capture outlives its lookup key: eviction drops the key while inheritance edges keep the node alive; touching
	// it puts the key back.
	for _, node := range c.reachableCaptures() {
		if node.AssembledPrompt == systemPrompt {
			c.touch(systemPrompt, node)

			return node, nil, nil
		}
	}

	// Inheritance is tried before any adoption route: a child that embeds its parent's prompt verbatim would otherwise
	// be re-keyed onto the parent's capture, dropping the child's wrapper text.
	embedded := c.findInheritedPrompts(systemPrompt, systemPrompt)
	//nolint:nestif // port of the reference; its control flow stays comparable
	if len(embedded) == 0 {
		matches := c.closestKnown(systemPrompt)
		diagnostic := &Diagnostic{SystemPrompt: systemPrompt, Matches: matches}
		// A query that is a recorded key minus its tail is the signature of pi#5581: an extension-triggered idle turn
		// skips before_agent_start.
		for _, m := range matches {
			if strings.HasPrefix(m.Key, systemPrompt) && len(m.Key) > len(systemPrompt) {
				source := m.Source
				if source == "" {
					source = "an unknown boundary"
				}

				//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
				return nil, diagnostic, fmt.Errorf("prompt-capture: this %d-char prompt is the %d-char capture recorded at "+
					"%s with its final %d chars missing. "+
					"That shape matches pi#5581: an extension-triggered idle turn (sendMessage with triggerTurn) skips "+
					"before_agent_start, "+
					"so the prompt lacks that turn's extension additions. The turn fails; the next user-typed turn resolves "+
					"normally. "+
					"Workaround: when idle, send a user message instead of triggerTurn.",
					utf16Len(systemPrompt), utf16Len(m.Key), source, utf16Len(m.Key[len(systemPrompt):]))
			}
		}

		divergent, keyLen, recorded := "?", 0, ""
		if len(matches) > 0 {
			divergent = strconv.Itoa(matches[0].FirstDivergent)

			keyLen = utf16Len(matches[0].Key)
			if matches[0].Source != "" {
				recorded = ", last recorded at " + matches[0].Source
			}
		}

		//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
		return nil, diagnostic, fmt.Errorf("prompt-capture: no capture for this %d-char system "+
			"prompt, and it embeds none of the %d known. "+
			"Closest known match diverges at offset %s (%d-char key%s). "+
			"Claude Code would receive none of this turn's context files, skills or custom instructions. "+
			"When the divergence sits at a section's opening tag, the capture and this prompt disagree about that section — "+
			"pi's mcp_servers since pi 0.99.2, or one an extension added. "+
			"Otherwise an extension loaded after claude-bridge rewrote the system prompt from before_agent_start — "+
			"one that wraps it is fine, one that rebuilds or strips it leaves nothing to match — "+
			"or pi rebuilt the prompt outside before_agent_start (a late-registered tool or fresh resource discovery).",
			utf16Len(systemPrompt), len(c.byKey), divergent, keyLen, recorded)
	}

	// Custom is the prompt itself and the edges keep their original offsets, so projectCustom substitutes the embedded
	// captures in place.
	return &Capture{
		AssembledPrompt: systemPrompt, Input: Input{Custom: systemPrompt}, Inherited: embedded, mu: &c.mu,
	}, nil, nil
}

//nolint:staticcheck // error text kept as the reference words it
var errCyclic = errors.New("Cyclic prompt inheritance")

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

	// A grandchild contains both its parent's key and the grandparent key nested inside it.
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
