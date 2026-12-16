package engine

import (
	"path"
	"slices"
	"strings"
)

// protectedTools are never pruned: their results carry state the model acts on (plans, to-dos, subagent reports,
// answers) or are the edit history itself. Every name is checked against the running session's registered tools.
var protectedTools = []string{ //nolint:gochecknoglobals // read-only list
	"agent", CompressTool, "ask", "edit", "goal", "write", "todo",
}

// ProtectedTools returns a copy of the built-in protected tool names.
func ProtectedTools() []string { return slices.Clone(protectedTools) }

// ProtectedToolNames returns the built-in and settings-added protected names, deduplicated and sorted.
func (s Settings) ProtectedToolNames() []string {
	names := map[string]bool{}

	for _, name := range slices.Concat(protectedTools, s.Protect.Tools) {
		if name != "" {
			names[name] = true
		}
	}

	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}

	slices.Sort(out)

	return out
}

// MissingProtectedTools returns the protected names that the running session has not registered.
func MissingProtectedTools(names []string, registered map[string]bool) []string {
	var missing []string

	for _, name := range names {
		if !registered[name] {
			missing = append(missing, name)
		}
	}

	return missing
}

// reason says why a result can go; the placeholder shows it to the model.
type reason string

const (
	reasonDuplicate  reason = "the same call was made again later; its newer result is below"
	reasonSuperseded reason = "a later read or write of this file replaced it"
	reasonFailed     reason = "the call failed several turns ago"
	reasonHand       reason = "the user pruned it by hand"
)

func (r reason) kind() string {
	switch r {
	case reasonDuplicate:
		return kindDuplicate
	case reasonSuperseded:
		return kindSuperseded
	case reasonFailed:
		return kindFailed
	case reasonHand:
		return kindHand
	default:
		return "other"
	}
}

//nolint:gochecknoglobals // read-only tables: tools that read a file, and tools that replace a whole file
var (
	readTools  = map[string]bool{"read": true, "read_file": true, "view": true}
	writeTools = map[string]bool{"write": true, "write_file": true, "create": true}
)

// find returns the prunable calls by ID.
func find(c *conversation, s Settings) map[string]reason {
	found := map[string]reason{}
	protected := s.protectedTools()
	firstOpenTurn := c.Turns - s.Protect.RecentTurns + 1

	eligible := func(x *call) bool {
		return x.Result >= 0 && x.Turn < firstOpenTurn && !protected[x.Tool] && x.Tokens >= s.Protect.MinTokens &&
			!protectedPath(x.path(), s.Protect.Paths)
	}

	if s.Strategies.Dedupe {
		dedupe(c, s.Strategies.DedupeTools, eligible, found)
	}

	if s.Strategies.Superseded {
		superseded(c, eligible, found)
	}

	if s.Strategies.Errors {
		for _, x := range c.Calls {
			if x.IsError && c.Turns-x.Turn >= s.Strategies.ErrorMinTurns && eligible(x) {
				found[x.ID] = reasonFailed
			}
		}
	}

	return found
}

// dedupe proposes every successful call that a later successful identical call repeats.
func dedupe(c *conversation, tools []string, eligible func(*call) bool, found map[string]reason) {
	allowed := map[string]bool{}
	for _, t := range tools {
		allowed[t] = true
	}

	latest := map[string]*call{}

	for _, x := range c.Calls {
		if allowed[x.Tool] && x.Result >= 0 && !x.IsError {
			latest[x.key()] = x
		}
	}

	for _, x := range c.Calls {
		if !allowed[x.Tool] || x.IsError {
			continue
		}

		if last := latest[x.key()]; last != nil && last != x && eligible(x) {
			addReason(found, x.ID, reasonDuplicate)
		}
	}
}

// superseded proposes a read that a later successful whole-file read or write of the same file replaced.
func superseded(c *conversation, eligible func(*call) bool, found map[string]reason) {
	for i, x := range c.Calls {
		if !readTools[x.Tool] || x.IsError || x.path() == "" {
			continue
		}

		for _, later := range c.Calls[i+1:] {
			if later.IsError || later.Result < 0 || cleanPath(later.path()) != cleanPath(x.path()) {
				continue
			}

			if replaces(later) && eligible(x) {
				addReason(found, x.ID, reasonSuperseded)

				break
			}
		}
	}
}

// replaces reports whether a successful call supersedes earlier reads of its file.
func replaces(c *call) bool { return writeTools[c.Tool] || (readTools[c.Tool] && c.wholeFile()) }

// addReason keeps the first reason found.
func addReason(found map[string]reason, id string, r reason) {
	if _, ok := found[id]; !ok {
		found[id] = r
	}
}

func protectedPath(p string, globs []string) bool {
	if p == "" {
		return false
	}

	p = cleanPath(strings.ReplaceAll(p, "\\", "/"))

	for _, g := range globs {
		if match(g, p) {
			return true
		}
	}

	return false
}

// match is glob matching with `*` and `?` inside a path segment and `**` across segments.
func match(pattern, name string) bool {
	if !strings.Contains(pattern, "/") {
		ok, _ := path.Match(pattern, path.Base(name))

		return ok
	}

	segments := func(s string) []string { return strings.Split(strings.TrimPrefix(s, "/"), "/") }

	return matchSegments(segments(pattern), segments(name))
}

func matchSegments(pattern, name []string) bool {
	for len(pattern) > 0 {
		if pattern[0] == "**" {
			for i := 0; i <= len(name); i++ {
				if matchSegments(pattern[1:], name[i:]) {
					return true
				}
			}

			return false
		}

		if len(name) == 0 {
			return false
		}

		if ok, _ := path.Match(pattern[0], name[0]); !ok {
			return false
		}

		pattern, name = pattern[1:], name[1:]
	}

	return len(name) == 0
}
