package skills

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestContentTableThenBody(t *testing.T) {
	var md style.Markdown

	v := View{
		fields: []Field{{"name", "demo"}, {"description", strings.Repeat("word ", 30)}},
		body:   "Body text",
	}

	lines := v.content(style.Palette{}, &md, nil, 40)
	for _, line := range lines {
		if ansi.StringWidth(line) > 40 {
			t.Errorf("row wider than 40: %q", ansi.Strip(line))
		}
	}

	text := ansi.Strip(strings.Join(lines, "\n"))

	sep := strings.Index(text, strings.Repeat(style.SectionSeparator, 40))
	if sep < 0 || strings.Index(text, "demo") > sep || strings.Index(text, "Body text") < sep {
		t.Errorf("want table, separator, body in order:\n%s", text)
	}

	if v.fields = nil; strings.Contains(ansi.Strip(strings.Join(v.content(style.Palette{}, &md, nil, 40), "\n")),
		style.SectionSeparator) {
		t.Error("a skill without frontmatter still draws a separator")
	}
}
