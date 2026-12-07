package crush

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

const skillCommand = "/skill:"

// skillInfo is a skill the `@` list offers.
type skillInfo struct{ Name, Description string }

// atToken is the `@word` the cursor ends: the word before column col (UTF-16 units, as PiG counts them) when it starts
// with `@` at the start of the line or after a space. start is its first unit.
func atToken(line string, col int) (token string, start int, ok bool) {
	units := utf16.Encode([]rune(line))
	col = min(max(col, 0), len(units))
	before := string(utf16.Decode(units[:col]))

	at := strings.LastIndex(before, "@")
	if at < 0 || strings.IndexFunc(before[at:], unicode.IsSpace) >= 0 {
		return "", 0, false
	}

	if at > 0 && !unicode.IsSpace([]rune(before[:at])[len([]rune(before[:at]))-1]) {
		return "", 0, false
	}

	return before[at:], len(utf16.Encode([]rune(before[:at]))), true
}

// skillItems are the skills matching the text after `@`, those that start with it first, then by name.
func skillItems(skills []skillInfo, query string) []sdk.AutocompleteItem {
	query = strings.ToLower(query)

	var starts, contains []skillInfo

	for _, skill := range skills {
		name := strings.ToLower(skill.Name)

		switch {
		case strings.HasPrefix(name, query):
			starts = append(starts, skill)
		case strings.Contains(name, query):
			contains = append(contains, skill)
		default:
		}
	}

	byName := func(a, b skillInfo) int { return strings.Compare(a.Name, b.Name) }
	slices.SortFunc(starts, byName)
	slices.SortFunc(contains, byName)

	items := make([]sdk.AutocompleteItem, 0, len(starts)+len(contains))

	for _, skill := range slices.Concat(starts, contains) {
		items = append(items, sdk.AutocompleteItem{
			Value: "@" + skill.Name, Label: "@" + skill.Name, Description: skill.Description,
		})
	}

	return items
}

// isSkillItem tells a skill of skillItems from a file item, whose label has no `@`.
func isSkillItem(item sdk.AutocompleteItem) bool {
	return item.Label != "" && item.Label == item.Value && strings.HasPrefix(item.Value, "@")
}

// applySkill chooses a skill: PiG runs a skill only from a message that starts with `/skill:name`, so the `@word` goes
// out of the line and the command goes to the start of the buffer.
func applySkill(lines []string, cursorLine, cursorCol int, item sdk.AutocompleteItem) sdk.AutocompleteCompletion {
	out := slices.Clone(lines)
	if len(out) == 0 {
		out = []string{""}
	}

	cursorLine = min(max(cursorLine, 0), len(out)-1)

	units := utf16.Encode([]rune(out[cursorLine]))
	cursorCol = min(max(cursorCol, 0), len(units))

	token, start, ok := atToken(out[cursorLine], cursorCol)
	if !ok {
		return sdk.AutocompleteCompletion{Lines: out, CursorLine: cursorLine, CursorCol: cursorCol}
	}

	tokenUnits := len(utf16.Encode([]rune(token)))
	out[cursorLine] = string(utf16.Decode(slices.Concat(units[:start], units[start+tokenUnits:])))
	col := start

	command := skillCommand + strings.TrimPrefix(item.Value, "@") + " "

	shift := len(utf16.Encode([]rune(command)))

	if rest, found := strings.CutPrefix(out[0], skillCommand); found {
		_, after, _ := strings.Cut(rest, " ")
		stripped := strings.TrimLeft(after, " ")
		shift -= len(utf16.Encode([]rune(out[0]))) - len(utf16.Encode([]rune(stripped)))
		out[0] = stripped
	}

	out[0] = command + out[0]

	if cursorLine == 0 {
		col = start + shift
	}

	return sdk.AutocompleteCompletion{Lines: out, CursorLine: cursorLine, CursorCol: col}
}
