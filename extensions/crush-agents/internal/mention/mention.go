// Package mention resolves `@name` in a user prompt to subagent runs and subagent modes, and writes the note that tells
// the model how to work with each.
package mention

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

// Names returns the `@names` in text, in order, without duplicates and without the `@`.
func Names(text string) []string {
	seen := map[string]bool{}

	var out []string

	for _, m := range token.FindAllStringSubmatch(text, -1) {
		name := strings.TrimRight(m[1], ".")
		if key := strings.ToLower(name); !seen[key] {
			seen[key] = true

			out = append(out, name)
		}
	}

	return out
}

// token is `@name` at the start or after whitespace or an opening bracket.
var token = regexp.MustCompile(`(?:^|[\s(\[{,])@([A-Za-z0-9][A-Za-z0-9._-]*)`)

// Note explains each mentioned run or subagent mode; "" when the prompt mentions none. Unknown names (file paths and
// the like) are left alone.
func Note(text string, runs []subagent.Snapshot, modes []mode.Mode, now time.Time) string {
	byID := map[string]subagent.Snapshot{}

	for _, r := range runs {
		byID[strings.ToLower(r.ID)] = r
	}

	byMode := map[string]mode.Mode{}

	for _, m := range modes {
		byMode[mode.Key(m.Name)] = m
	}

	var lines []string

	for _, name := range Names(text) {
		key := strings.ToLower(name)

		if r, ok := byID[key]; ok {
			lines = append(lines, runLine(r, now))

			continue
		}

		if m, ok := byMode[key]; ok {
			lines = append(lines, fmt.Sprintf(
				"@%s is the subagent mode %q (%s): start it with the agent tool, subagent_type=%q.",
				name, m.Name, m.Description, m.Name,
			))
		}
	}

	if len(lines) == 0 {
		return ""
	}

	return "The user's message mentions crush-agents subagents:\n" + strings.Join(lines, "\n")
}

func runLine(r subagent.Snapshot, now time.Time) string {
	var b strings.Builder

	fmt.Fprintf(&b, "@%s is a subagent of this session (mode %s, %s", r.ID, r.Mode, r.Status)

	if r.Status.Finished() {
		fmt.Fprintf(&b, " %s ago", now.Sub(r.Ended).Round(time.Second))
	}

	fmt.Fprintf(&b, "; task: %s).", r.Description)

	if r.Status.Finished() {
		fmt.Fprintf(&b, " agent action=status id=%q returns its report; "+
			"agent action=run resume=%q continues it with its context.",
			r.ID, r.ID)
	} else {
		fmt.Fprintf(&b, " agent action=steer id=%q sends it a message; "+
			"agent action=status id=%q wait=true waits for its report.",
			r.ID, r.ID)
	}

	if r.Worktree != nil {
		fmt.Fprintf(&b, " It works in %s on branch %s.", r.Worktree.Path, r.Worktree.Branch)
	}

	if r.SessionFile != "" {
		fmt.Fprintf(&b, " Full transcript: read_session path=%q.", r.SessionFile)
	}

	return b.String()
}
