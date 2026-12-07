package skills

import "strings"

// Field is one key of a skill's frontmatter.
type Field struct{ Key, Value string }

const frontmatterFence = "---"

// Parse splits a SKILL.md into its frontmatter fields, in file order, and its body. The frontmatter is the block
// between two `---` lines at the top; without one every line is body. Values are plain `key: value` pairs; `>` folds
// the indented lines after it into one line and `|` keeps their breaks; surrounding quotes are dropped.
func Parse(src string) (fields []Field, body string) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")

	if len(lines) == 0 || strings.TrimSpace(lines[0]) != frontmatterFence {
		return nil, src
	}

	end := -1

	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == frontmatterFence {
			end = i

			break
		}
	}

	if end < 0 {
		return nil, src
	}

	fields = parseFields(lines[1:end])
	body = strings.TrimLeft(strings.Join(lines[end+1:], "\n"), "\n")

	return fields, body
}

func parseFields(lines []string) []Field {
	var fields []Field

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		key, value, ok := strings.Cut(line, ":")

		if !ok || strings.TrimSpace(key) == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}

		value = strings.TrimSpace(value)

		var rest []string

		for i+1 < len(lines) && (strings.HasPrefix(lines[i+1], " ") || strings.HasPrefix(lines[i+1], "\t") ||
			strings.TrimSpace(lines[i+1]) == "") {
			rest = append(rest, strings.TrimSpace(lines[i+1]))
			i++
		}

		fields = append(fields, Field{Key: strings.TrimSpace(key), Value: scalar(value, rest)})
	}

	return fields
}

// scalar joins a value and its indented continuation lines according to its block indicator.
func scalar(value string, rest []string) string {
	for len(rest) > 0 && rest[len(rest)-1] == "" {
		rest = rest[:len(rest)-1]
	}

	switch {
	case strings.HasPrefix(value, "|"):
		return strings.Join(rest, "\n")
	case strings.HasPrefix(value, ">"):
		return strings.Join(strings.Fields(strings.Join(rest, " ")), " ")
	default:
		return unquote(strings.Join(strings.Fields(strings.Join(append([]string{value}, rest...), " ")), " "))
	}
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}

	return s
}
