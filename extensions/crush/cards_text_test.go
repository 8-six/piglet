package crush

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
)

func TestTextBodies(t *testing.T) {
	tests := []struct {
		name string
		body cards.Body
		args map[string]any
		res  cards.Result
		want string
	}{
		{name: "empty output", body: cards.Output, res: cards.Result{}, want: "No output"},
		{name: "empty output with an image shows nothing", body: cards.Output, res: cards.Result{Images: 1}, want: ""},
		{name: "output keeps lines", body: cards.Output, res: cards.Result{Text: "a\r\nb\n\n"}, want: "a\nb"},
		{
			name: "read numbers from the offset and leaves the note unnumbered", body: readBody,
			args: map[string]any{"offset": float64(9)},
			res:  cards.Result{Text: "a\nb\n\n[3 more lines in file. Use offset=11 to continue.]"},
			want: " 9  a\n10  b\n[3 more lines in file. Use offset=11 to continue.]",
		},
		{name: "read without a note", body: readBody, res: cards.Result{Text: "x\ny"}, want: "1  x\n2  y"},
		{
			name: "write numbers the content", body: writeBody, args: map[string]any{"content": "x\ny"},
			want: "1  x\n2  y",
		},
		{
			name: "write without content shows the output", body: writeBody, res: cards.Result{Text: "wrote 3 bytes"},
			want: "wrote 3 bytes",
		},
		{
			name: "edit without a diff shows the text", body: editBody, res: cards.Result{Text: "done"}, want: "done",
		},
		{
			name: "edit diff", body: editBody,
			res:  cards.Result{Details: map[string]any{"diff": "-1 old\n+1 new"}},
			want: "-1 old\n+1 new",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(tt.body(nil, tt.args, tt.res), "\n")
			if got != tt.want {
				t.Errorf("body =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestEditBodyColoursAddedRemovedAndContext(t *testing.T) {
	mark := rowtext.Paint(func(token, text string) string { return "<" + token + ">" + text })

	got := editBody(mark, nil, cards.Result{Details: map[string]any{"diff": "+a\n-b\n c"}})
	want := []string{"<toolDiffAdded>+a", "<toolDiffRemoved>-b", "<toolDiffContext> c"}

	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestErrorRowsPaintEveryLine(t *testing.T) {
	mark := rowtext.Paint(func(token, text string) string { return "<" + token + ">" + text })

	got := cards.ErrorRows(mark, "boom\nagain\n")
	if strings.Join(got, "|") != "<error>boom|<error>again" {
		t.Errorf("rows = %q", got)
	}
}

func TestNumberedAlignsTheNumbers(t *testing.T) {
	got := numbered(nil, []string{"a", "b"}, 9)
	if strings.Join(got, "|") != " 9  a|10  b" {
		t.Errorf("rows = %q", got)
	}
}

func TestSplitReadNote(t *testing.T) {
	code, note := splitReadNote("a\n\n[1 more line in file.]\n")
	if code != "a" || note != "[1 more line in file.]" {
		t.Errorf("split = %q, %q", code, note)
	}

	code, note = splitReadNote("a\n\n[not a note] trailing")
	if code != "a\n\n[not a note] trailing" || note != "" {
		t.Errorf("text with brackets inside = %q, %q", code, note)
	}
}
