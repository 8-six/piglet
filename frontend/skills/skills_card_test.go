package skills

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestSource(t *testing.T) {
	skill := &fe.View{Root: fe.ViewNode{Kind: fe.ViewKindSkillInvocation, Name: "commit", Text: "# Steps"}}
	empty := &fe.View{Root: fe.ViewNode{Kind: fe.ViewKindSkillInvocation, Name: "commit"}}

	name, content, ok := Source(fe.Lines{Lines: []string{"x"}, View: skill})
	if !ok || name != "commit" || content != "# Steps" {
		t.Errorf("Source = %q %q %v", name, content, ok)
	}

	if _, _, ok := Source(fe.Lines{Lines: []string{"x"}}); ok {
		t.Error("plain lines taken for a skill")
	}

	if _, _, ok := Source(fe.Lines{View: empty}); ok {
		t.Error("a skill with no text taken for a skill card")
	}
}

func TestLines(t *testing.T) {
	var md style.Markdown

	text := ansi.Strip(strings.Join(Lines(style.Palette{}, &md, nil, 40, "commit", "# Steps\n\n- one\n- two"), "\n"))
	for _, want := range []string{"▲ commit", "Steps", "one", "two"} {
		if !strings.Contains(text, want) {
			t.Errorf("skill lacks %q:\n%s", want, text)
		}
	}

	if strings.Contains(text, "# Steps") {
		t.Errorf("heading marker left in:\n%s", text)
	}
}
