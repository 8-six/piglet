// Package git reads the state of the session's working tree from the git binary: branch distance, stashes and changed
// files, as the sidebar shows them.
package git

import (
	"strconv"
	"strings"
)

// Status is the repository's state as the sidebar shows it next to the branch; the frontend reads it as
// frontend/sidebar.Git. Every count is of files, except Stashes and the commit counts.
type Status struct {
	// State is the operation in progress: merge, rebase, cherry-pick, revert or bisect; empty when none.
	State     string `json:"state,omitempty"`
	Behind    int    `json:"behind,omitempty"`
	Ahead     int    `json:"ahead,omitempty"`
	Stashes   int    `json:"stashes,omitempty"`
	Conflicts int    `json:"conflicts,omitempty"`
	Staged    int    `json:"staged,omitempty"`
	Unstaged  int    `json:"unstaged,omitempty"`
	Untracked int    `json:"untracked,omitempty"`
}

// Parse reads the output of `git status --porcelain=v2 --branch --show-stash`. State is left empty; [Read] fills it.
func Parse(out string) Status {
	var g Status

	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.ab "):
			g.Ahead, g.Behind = aheadBehind(line)
		case strings.HasPrefix(line, "# stash "):
			// A malformed count stays 0.
			g.Stashes, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "# stash ")))
		case strings.HasPrefix(line, "? "):
			g.Untracked++
		case strings.HasPrefix(line, "u "):
			g.Conflicts++
		case strings.HasPrefix(line, "1 "), strings.HasPrefix(line, "2 "):
			g.countChange(line)
		default:
		}
	}

	return g
}

// aheadBehind reads "# branch.ab +A -B".
func aheadBehind(line string) (ahead, behind int) {
	plus, minus, _ := strings.Cut(strings.TrimPrefix(line, "# branch.ab "), " ")
	ahead, _ = strconv.Atoi(strings.TrimPrefix(plus, "+"))   // a malformed count stays 0
	behind, _ = strconv.Atoi(strings.TrimPrefix(minus, "-")) // a malformed count stays 0

	return ahead, behind
}

// countChange counts an ordinary or renamed entry as staged and/or unstaged from its XY field.
func (g *Status) countChange(line string) {
	fields := strings.Fields(line)
	if len(fields) < 2 || len(fields[1]) != 2 {
		return
	}

	if fields[1][0] != '.' {
		g.Staged++
	}

	if fields[1][1] != '.' {
		g.Unstaged++
	}
}
