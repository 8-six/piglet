package dialog

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestParseSkill(t *testing.T) {
	tests := []struct {
		name       string
		src        string
		wantFields []Field
		wantBody   string
	}{
		{
			name: "plain pairs", src: "---\nname: demo\ndescription: \"Quoted: text\"\n---\n\n# Hi\n",
			wantFields: []Field{{"name", "demo"}, {"description", "Quoted: text"}}, wantBody: "# Hi\n",
		},
		{
			name: "folded and literal", src: "---\ndescription: >\n  one\n  two\nnotes: |\n  a\n  b\nlast: x\n---\nbody",
			wantFields: []Field{{"description", "one two"}, {"notes", "a\nb"}, {"last", "x"}}, wantBody: "body",
		},
		{
			name: "plain continuation", src: "---\ndescription: first\n  second\n---\nb",
			wantFields: []Field{{"description", "first second"}}, wantBody: "b",
		},
		{name: "no frontmatter", src: "# Only body\n", wantBody: "# Only body\n"},
		{name: "unclosed", src: "---\nname: x\n", wantBody: "---\nname: x\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields, body := ParseSkill(tt.src)
			if !slices.Equal(fields, tt.wantFields) || body != tt.wantBody {
				t.Errorf("ParseSkill = %v, %q; want %v, %q", fields, body, tt.wantFields, tt.wantBody)
			}
		})
	}
}

func TestViewKey(t *testing.T) {
	tests := []struct {
		input     string
		want      Key
		wantTaken bool
	}{
		{"\x1b", KeyClose, true},
		{"\x1b[27u", KeyClose, true},
		{"\x1b[27;1:1u", KeyClose, true},
		{"\x1b[27;1:3u", KeyNone, true},
		{"\x1b[A", KeyUp, true},
		{"\x1b[1;1:2B", KeyDown, true},
		{"\x1b[5~", KeyPageUp, true},
		{"\x1b[6~", KeyPageDown, true},
		{"\x1b[F", KeyBottom, true},
		{"x", KeyNone, true},
		{"\x1b[108;5u", KeyNone, true},
		{"\x03", KeyNone, false},
		{"\x1b[?62;c", KeyNone, false},
		{"\x1b]11;rgb:0000/0000/0000\x1b\\", KeyNone, false},
	}

	for _, tt := range tests {
		t.Run(strings.ReplaceAll(tt.input, "\x1b", "ESC"), func(t *testing.T) {
			got, taken := ViewKey(tt.input)
			if got != tt.want || taken != tt.wantTaken {
				t.Errorf("ViewKey(%q) = %v, %v; want %v, %v", tt.input, got, taken, tt.want, tt.wantTaken)
			}
		})
	}
}

func TestSkillViewScrollsAndFits(t *testing.T) {
	var md style.Markdown

	var view SkillView

	body := strings.Repeat("line of text\n\n", 40)
	view.Open("demo", []Field{{"name", "demo"}, {"description", strings.Repeat("long ", 60)}}, body)

	block := view.Render(style.Palette{}, &md, nil, 200, 40)
	width, height := Size(200, 40)

	if width != SkillMaxWidth || height != 32 || len(block.Lines) != height {
		t.Fatalf("size = %dx%d with %d rows, want %dx32", width, height, len(block.Lines), SkillMaxWidth)
	}

	for _, line := range block.Lines {
		if got := ansi.StringWidth(line); got != width {
			t.Fatalf("row is %d cells, want %d: %q", got, width, line)
		}
	}

	first := ansi.Strip(strings.Join(block.Lines, "\n"))
	if !strings.Contains(first, "name") || !strings.Contains(first, "esc close") {
		t.Errorf("viewer lacks the table or the help line:\n%s", first)
	}

	view.Page(1)

	scrolled := ansi.Strip(strings.Join(view.Render(style.Palette{}, &md, nil, 200, 40).Lines, "\n"))
	if strings.Contains(scrolled, "description") || scrolled == first {
		t.Errorf("a page down did not scroll the table away:\n%s", scrolled)
	}

	view.Scroll(-1000)

	if view.offset != 0 {
		t.Errorf("offset = %d after scrolling past the top", view.offset)
	}

	view.Bottom()

	if view.offset != view.total-view.view {
		t.Errorf("offset = %d, want the last page %d", view.offset, view.total-view.view)
	}
}
