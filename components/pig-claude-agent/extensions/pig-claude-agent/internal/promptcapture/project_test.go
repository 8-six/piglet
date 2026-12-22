package promptcapture

import (
	"errors"
	"strings"
	"testing"
)

func skill(name string) map[string]any { return map[string]any{"name": name, "filePath": "/" + name} }

func TestProjectPromptCapture_OrdersTheParts(t *testing.T) {
	c := NewCaptures(0, nil)
	c.Record("p", Input{
		Custom: "CUSTOM", Append: "APPEND", ContextFiles: []ContextFile{{Path: "/AGENTS.md", Content: "RULES"}},
		Skills: []map[string]any{skill("s1")}, Sections: []Section{{Name: "mine", Text: "M"}, {Name: "empty"}},
	}, "")

	capture, _ := c.Resolve("p")

	got, err := ProjectPromptCapture(capture, "mcp", "/log")
	if err != nil {
		t.Fatal(err)
	}

	at := 0
	for _, want := range []string{"RULES", "<name>s1</name>", "CUSTOM", "APPEND", "<mine>\nM\n</mine>"} {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("%q missing or out of order:\n%s", want, got)
		}

		at += i
	}

	if strings.Contains(got, "<empty>") {
		t.Error("an empty section was sent")
	}
}

func TestProjectPromptCapture_SubstitutesInheritedOnce(t *testing.T) {
	c := NewCaptures(0, nil)
	c.Record("PARENT", Input{Append: "from parent", Skills: []map[string]any{skill("s1")}}, "")
	c.Record("a PARENT b", Input{Custom: "a PARENT b", Skills: []map[string]any{skill("s1"), skill("s2")}}, "")

	capture, _ := c.Resolve("a PARENT b")

	got, err := ProjectPromptCapture(capture, "mcp", "/log")
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(got, "PARENT") || !strings.Contains(got, "from parent") ||
		strings.Count(got, "<name>s1</name>") != 1 || !strings.Contains(got, "<name>s2</name>") {
		t.Errorf("projection:\n%s", got)
	}
}

func TestProjectPromptCapture_RefusesHarnessTextAndCycles(t *testing.T) {
	for _, custom := range []string{"x\n" + PiPreamble, "see docs/custom-provider.md and docs/packages.md"} {
		_, err := ProjectPromptCapture(&Capture{Input: Input{Custom: custom}}, "none", "/log")
		if err == nil || !strings.Contains(err.Error(), "refusing to send") {
			t.Errorf("%q: %v", custom, err)
		}
	}

	_, err := ProjectPromptCapture(&Capture{Input: Input{Custom: "quoted " + PiPreamble}}, "none", "/log")
	if err != nil {
		t.Errorf("a mid-line mention was refused: %v", err)
	}

	loop := &Capture{Input: Input{Custom: "ab"}}
	loop.Inherited = []InheritedPrompt{{Start: 0, End: 1, Parent: loop}}

	_, err = ProjectPromptCapture(loop, "none", "/log")
	if !errors.Is(err, errCyclic) {
		t.Errorf("cycle = %v", err)
	}
}

func TestUTF16Len_CountsSurrogatePairs(t *testing.T) {
	if got := utf16Len("aé😀"); got != 4 {
		t.Errorf("length = %d", got)
	}
}
