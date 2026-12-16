package skills

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestTableWrapsAlignedAndParsesFoldedDescription(t *testing.T) {
	src := "---\nname: demo\ndescription: >\n  A long description that wraps\n" +
		"  onto another line inside this narrow table\n---\n\nBody\n"
	fields, body := Parse(src)

	want := "A long description that wraps onto another line inside this narrow table"
	if len(fields) != 2 || fields[1].Value != want || !strings.Contains(body, "Body") {
		t.Fatalf("parse = %#v body=%q", fields, body)
	}

	palette := style.Resolve(nil)
	view := View{fields: fields}
	lines := view.table(palette, 30)

	if len(lines) < 3 {
		t.Fatalf("table = %#v", lines)
	}

	valueColumn := strings.Index(ansi.Strip(lines[0]), "demo")
	if valueColumn <= 0 {
		t.Fatalf("first line = %q", ansi.Strip(lines[0]))
	}

	for _, line := range lines {
		if ansi.StringWidth(line) > 30 {
			t.Fatalf("line overflows 30 cells: %q", ansi.Strip(line))
		}
	}

	for _, line := range lines[2:] {
		if !strings.HasPrefix(ansi.Strip(line), strings.Repeat(" ", valueColumn)) {
			t.Fatalf("continuation not aligned at %d: %q", valueColumn, ansi.Strip(line))
		}
	}
}
