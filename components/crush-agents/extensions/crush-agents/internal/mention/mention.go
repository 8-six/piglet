// Package mention resolves `@name` in a user prompt to subagent runs and subagent modes, and writes the note that tells
// the model how to work with each.
package mention

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

// Candidate is one completion for `@`.
type Candidate struct {
	// Value is the text inserted, with its @.
	Value       string
	Description string
}

// Prefix returns the `@word` that ends at the cursor (a UTF-16 column, as PiG counts) and its start column; ok is false
// when the cursor is not on a mention.
func Prefix(line string, col int) (prefix string, start int, ok bool) {
	units := utf16.Encode([]rune(line))
	if col > len(units) {
		col = len(units)
	}

	i := col

	for i > 0 && isNameUnit(units[i-1]) {
		i--
	}

	if i == 0 || units[i-1] != '@' {
		return "", 0, false
	}

	at := i - 1
	if at > 0 && !isBoundary(units[at-1]) {
		return "", 0, false
	}

	return string(utf16.Decode(units[at:col])), at, true
}

// Filter returns the candidates whose value starts with prefix (both with `@`), case-insensitively.
func Filter(candidates []Candidate, prefix string) []Candidate {
	var out []Candidate

	for _, c := range candidates {
		if strings.HasPrefix(strings.ToLower(c.Value), strings.ToLower(prefix)) {
			out = append(out, c)
		}
	}

	return out
}

// isNameUnit reports whether the UTF-16 unit u can be part of a mention name.
func isNameUnit(u uint16) bool {
	return u == '-' || u == '_' || u == '.' || (u >= '0' && u <= '9') || (u >= 'a' && u <= 'z') || (u >= 'A' && u <= 'Z')
}

// isBoundary reports whether u can come right before an @ that starts a mention.
func isBoundary(u uint16) bool {
	return u == ' ' || u == '\t' || u == '(' || u == '[' || u == '{' || u == ','
}

// Apply replaces the `@word` before the cursor with value and a space.
func Apply(lines []string, line, col int, value, prefix string) Completion {
	out := append([]string{}, lines...)

	units := utf16.Encode([]rune(out[line]))
	col = min(col, len(units))

	start := max(col-len(utf16.Encode([]rune(prefix))), 0)
	inserted := utf16.Encode([]rune(value + " "))

	merged := slices.Concat(units[:start], inserted, units[col:])
	out[line] = string(utf16.Decode(merged))

	return Completion{Lines: out, CursorLine: line, CursorCol: start + len(inserted)}
}

// Completion has the fields of sdk.AutocompleteCompletion, which callers convert it to.
type Completion struct {
	// Lines are the editor's lines after the completion.
	Lines []string
	// CursorLine is the cursor's line after it.
	CursorLine int
	// CursorCol is the cursor's column after it.
	CursorCol int
}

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

// Note explains each mentioned run or subagent mode; "" when the prompt mentions none.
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

// Skill is a skill the session can load, as PiG lists it for the system prompt.
type Skill struct {
	Name        string
	Description string
	// Path is the skill's SKILL.md.
	Path string
}

// SkillCandidates are the `@<skill>` completions, skipping names already taken by other candidates (runs and subagent
// modes win).
func SkillCandidates(skills []Skill, taken []Candidate) []Candidate {
	used := map[string]bool{}

	for _, c := range taken {
		used[strings.ToLower(c.Value)] = true
	}

	var out []Candidate

	for _, s := range skills {
		value := "@" + s.Name
		if used[strings.ToLower(value)] {
			continue
		}

		used[strings.ToLower(value)] = true
		out = append(out, Candidate{Value: value, Description: "skill: " + s.Description})
	}

	return out
}

// SkillNote tells the model to load each skill the prompt mentions; "" when it mentions none.
func SkillNote(text string, skills []Skill, exclude map[string]bool) string {
	byName := map[string]Skill{}

	for _, s := range skills {
		byName[strings.ToLower(s.Name)] = s
	}

	var lines []string

	for _, name := range Names(text) {
		key := strings.ToLower(name)
		if exclude[key] {
			continue
		}

		if s, ok := byName[key]; ok {
			lines = append(lines, fmt.Sprintf("@%s is the skill %q (%s): read %s now and follow it for this request.",
				name, s.Name, s.Description, s.Path))
		}
	}

	if len(lines) == 0 {
		return ""
	}

	return "The user's message mentions skills:\n" + strings.Join(lines, "\n")
}
