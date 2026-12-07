package skills

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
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
		{
			name: "windows line ends", src: "---\r\nname: demo\r\n---\r\nbody",
			wantFields: []Field{{"name", "demo"}}, wantBody: "body",
		},
		{name: "single quotes", src: "---\nname: 'demo'\n---\n", wantFields: []Field{{"name", "demo"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields, body := Parse(tt.src)
			if !slices.Equal(fields, tt.wantFields) || body != tt.wantBody {
				t.Errorf("Parse = %v, %q; want %v, %q", fields, body, tt.wantFields, tt.wantBody)
			}
		})
	}
}
