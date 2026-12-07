package mention

import (
	"fmt"
	"strings"
)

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

// SkillNote tells the model to load each skill the prompt mentions; "" when it mentions none. Names in exclude (runs
// and subagent modes, which win a clash) are skipped.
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
