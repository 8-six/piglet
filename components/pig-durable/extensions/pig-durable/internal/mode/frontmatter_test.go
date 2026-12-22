package mode

import (
	"errors"
	"slices"
	"testing"
)

func TestParse_FieldsAndDefaults(t *testing.T) {
	m, err := Parse("/x/Helper.md", []byte(
		"\xef\xbb\xbf---\r\neffort: high\r\nmaxTurns: 4\r\ntools: read, agent_spawn\r\n---\r\nBody\r\n"))
	if err != nil {
		t.Fatal(err)
	}

	if m.Name != "Helper" || m.Role != RoleSubagent || m.PromptMode != PromptAppend || m.Prompt != "Body" {
		t.Errorf("mode = %+v", m)
	}

	if m.Thinking != "high" || m.MaxTurns != 4 || !slices.Equal(m.Tools, []string{"read", "agent"}) {
		t.Errorf("mode = %+v", m)
	}
}

func TestParse_ToolShapes(t *testing.T) {
	for body, want := range map[string][]string{
		"tools: all":        nil,
		"tools: none":       {},
		"tools: [read, ls]": {"read", "ls"},
	} {
		m, err := Parse("a.md", []byte("---\n"+body+"\n---\n"))
		if err != nil || !slices.Equal(m.Tools, want) || (m.Tools == nil) != (want == nil) {
			t.Errorf("%s = %#v, %v", body, m.Tools, err)
		}
	}

	m, err := Parse("a.md", []byte("---\ntools:\n  bash: false\n  read: true\ndisallowed_tools: edit\n---\n"))
	if err != nil || !slices.Equal(m.DisallowedTools, []string{"bash", "edit"}) {
		t.Errorf("disabled = %v, %v", m.DisallowedTools, err)
	}
}

func TestParse_Errors(t *testing.T) {
	_, err := Parse("a.md", []byte("---\nmode: x\n---\n"))
	if !errors.Is(err, errInvalidRole) {
		t.Errorf("role = %v", err)
	}

	_, err = Parse("a.md", []byte("---\nprompt_mode: x\n---\n"))
	if !errors.Is(err, errInvalidPromptMode) {
		t.Errorf("prompt mode = %v", err)
	}

	_, err = Parse("a.md", []byte("---\n: :\n---\n"))
	if err == nil {
		t.Error("bad YAML was accepted")
	}

	m, err := Parse("a.md", []byte("---\nunterminated"))
	if err != nil || m.Prompt != "---\nunterminated" {
		t.Errorf("unterminated = %q, %v", m.Prompt, err)
	}
}
