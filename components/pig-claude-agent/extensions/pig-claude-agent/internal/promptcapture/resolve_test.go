package promptcapture

import (
	"strings"
	"testing"
)

func TestResolveOrDerive_ExactEmptyAndEvicted(t *testing.T) {
	c := NewCaptures(1, nil)

	got, err := c.ResolveOrDerive("")
	if got != nil || err != nil {
		t.Errorf("empty = %v, %v", got, err)
	}

	c.Record("parent", Input{}, "")
	c.Record("child <parent>", Input{Custom: "child <parent>"}, "")

	// The parent's key was evicted, but the child still holds it.
	got, err = c.ResolveOrDerive("parent")
	if err != nil || got.AssembledPrompt != "parent" {
		t.Errorf("evicted = %v, %v", got, err)
	}
}

func TestResolveOrDerive_DerivesFromAnEmbeddedPrompt(t *testing.T) {
	c := NewCaptures(0, nil)
	c.Record("base", Input{}, "")

	got, err := c.ResolveOrDerive("wrap[base]end")
	if err != nil || len(got.Inherited) != 1 || got.Inherited[0].Start != 5 || got.Inherited[0].End != 9 {
		t.Fatalf("derived = %+v, %v", got, err)
	}

	if c.Size() != 1 {
		t.Error("a derived capture was retained")
	}
}

func TestResolveOrDerive_DiagnosesAnUnknownPrompt(t *testing.T) {
	var seen []Diagnostic

	c := NewCaptures(0, func(d Diagnostic) { seen = append(seen, d) })
	c.Record("héllo world and tail", Input{}, "agent_start")

	for prompt, want := range map[string]string{
		"héllo world": "pi#5581",
		"héllo there": "diverges at offset 6",
	} {
		_, err := c.ResolveOrDerive(prompt)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", prompt, err)
		}
	}

	if len(seen) != 2 || seen[0].Matches[0].Source != "agent_start" {
		t.Errorf("diagnostics = %+v", seen)
	}
}
