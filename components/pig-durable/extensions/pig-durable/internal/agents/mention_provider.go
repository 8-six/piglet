package agents

import (
	"fmt"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/mention"
)

// The glyphs this package draws, matching the frontend's style/glyphs.go: an extension cannot import the frontend, so
// it keeps its own copy of the tokens it uses.
const (
	glyphEllipsis = "…" // text cut short
)

// registerMentionCompletion offers `@<run id>` and `@<subagent mode>` in the editor, before whatever the chain offered
// for `@` (file paths).
func (a *agents) registerMentionCompletion(ctx sdk.Context) error {
	return ctx.AddAutocompleteProvider(
		func(_ sdk.Context, current *sdk.AutocompleteProvider) (*sdk.AutocompleteProvider, error) {
			return a.mentionProvider(current), nil
		},
	)
}

// mentionProvider wraps current, which may be nil, with the @ completions.
func (a *agents) mentionProvider(current *sdk.AutocompleteProvider) *sdk.AutocompleteProvider {
	triggers := []string{"@"}

	if current != nil {
		triggers = append(triggers, current.TriggerCharacters...)
	}

	return &sdk.AutocompleteProvider{
		TriggerCharacters: triggers,

		GetSuggestions: func(
			c sdk.Context, lines []string, line, col int, force bool,
		) (*sdk.AutocompleteSuggestions, error) {
			return a.mentionSuggestions(current, c, lines, line, col, force), nil
		},

		ApplyCompletion: func(
			c sdk.Context, lines []string, line, col int, item sdk.AutocompleteItem, prefix string,
		) (sdk.AutocompleteCompletion, error) {
			if a.isMentionCandidate(item.Value) && line >= 0 && line < len(lines) {
				return sdk.AutocompleteCompletion(mention.Apply(lines, line, col, item.Value, prefix)), nil
			}

			if current != nil && current.ApplyCompletion != nil {
				return current.ApplyCompletion(c, lines, line, col, item, prefix)
			}

			return sdk.AutocompleteCompletion(mention.Apply(lines, line, col, item.Value, prefix)), nil
		},

		ShouldTriggerFileCompletion: func(c sdk.Context, lines []string, line, col int) (bool, error) {
			if current != nil && current.ShouldTriggerFileCompletion != nil {
				return current.ShouldTriggerFileCompletion(c, lines, line, col)
			}

			return true, nil
		},
	}
}

// mentionSuggestions are our candidates for the word at the cursor, then current's when its prefix matches.
func (a *agents) mentionSuggestions(
	current *sdk.AutocompleteProvider, c sdk.Context, lines []string, line, col int, force bool,
) *sdk.AutocompleteSuggestions {
	var theirs *sdk.AutocompleteSuggestions

	if current != nil && current.GetSuggestions != nil {
		theirs, _ = current.GetSuggestions(c, lines, line, col, force)
	}

	if line < 0 || line >= len(lines) {
		return theirs
	}

	prefix, _, ok := mention.Prefix(lines[line], col)
	if !ok {
		return theirs
	}

	ours := mention.Filter(a.mentionCandidates(), prefix)
	if len(ours) == 0 {
		return theirs
	}

	items := make([]sdk.AutocompleteItem, 0, len(ours))

	for _, cand := range ours {
		items = append(items, sdk.AutocompleteItem{Value: cand.Value, Label: cand.Value, Description: cand.Description})
	}

	if theirs != nil && theirs.Prefix == prefix {
		items = append(items, theirs.Items...)
	}

	return &sdk.AutocompleteSuggestions{Items: items, Prefix: prefix}
}

// mentionCandidates are the @ completions: run IDs, subagent modes, then skills.
func (a *agents) mentionCandidates() []mention.Candidate {
	var out []mention.Candidate

	for _, r := range a.registry.Snapshots() {
		out = append(out, mention.Candidate{
			Value: "@" + r.ID, Description: fmt.Sprintf("subagent %s: %s", r.Status, r.Description),
		})
	}

	for _, m := range a.catalogNow().Subagents() {
		out = append(out, mention.Candidate{Value: "@" + m.Name, Description: "subagent mode: " + m.Description})
	}

	return append(out, mention.SkillCandidates(a.skillsNow(), out)...)
}

// subagentNames are the lower-case run IDs and subagent mode names, which win a clash with a skill name.
func (a *agents) subagentNames() map[string]bool {
	names := map[string]bool{}

	for _, r := range a.registry.Snapshots() {
		names[strings.ToLower(r.ID)] = true
	}

	for _, m := range a.catalogNow().Subagents() {
		names[strings.ToLower(m.Name)] = true
	}

	return names
}

// refreshSkills reads the session's skills from PiG; on failure the last list stays.
func (a *agents) refreshSkills(ctx sdk.Context) {
	opts, err := ctx.GetSystemPromptOptions()
	if err != nil {
		return
	}

	skills := make([]mention.Skill, 0, len(opts.Skills))

	for _, s := range opts.Skills {
		skills = append(skills, mention.Skill{Name: s.Name, Description: s.Description, Path: s.FilePath})
	}

	a.mu.Lock()
	a.skills = skills
	a.mu.Unlock()
}

// skillsNow is the last skill list read from PiG.
func (a *agents) skillsNow() []mention.Skill {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.skills
}

func (a *agents) isMentionCandidate(value string) bool {
	for _, c := range a.mentionCandidates() {
		if c.Value == value {
			return true
		}
	}

	return false
}
