package promptcapture

import (
	"regexp"
	"testing"
)

const (
	piHarness = "You are an expert coding assistant operating inside pi. Pi documentation: pi packages " +
		"(docs/packages.md)."
	parentKey = piHarness + "\n\n<project_context>raw parent context</project_context>\nCurrent working " +
		"directory: /parent"
	childSuffix = "\n\n<sub_agent_context>child rules</sub_agent_context>\n\n<active_agent name=\"Plan\"/>\n\n# " +
		"Environment\nWorking directory: /child\n\n<agent_instructions>plan carefully</agent_instructions>"
	childKey   = parentKey + childSuffix + "\nCurrent working directory: /child"
	mcpContent = "- mcp__github (codemode): GitHub tools"
	mcpSection = "<mcp_servers>\n" + mcpContent + "\n</mcp_servers>"
	debugPath  = "/agent/claude-bridge.log"
)

func skill(name string, disabled ...bool) map[string]any {
	return map[string]any{
		"name":                   name,
		"description":            name + " description",
		"filePath":               "/skills/" + name + "/SKILL.md",
		"baseDir":                "/skills/" + name,
		"disableModelInvocation": len(disabled) > 0 && disabled[0],
	}
}

func agents(content string) []ContextFile {
	return []ContextFile{{Path: "/AGENTS.md", Content: content}}
}

func project(t *testing.T, c *Captures, key string) string {
	t.Helper()

	found, ok := c.Resolve(key)
	if !ok {
		t.Fatalf("missing capture for %.30s", key)
	}

	out, err := ProjectPromptCapture(found, "mcp", debugPath)
	if err != nil {
		t.Fatalf("project: %v", err)
	}

	return out
}

func mustMatch(t *testing.T, pattern, text string) {
	t.Helper()

	if !regexp.MustCompile(pattern).MatchString(text) {
		t.Errorf("want match for %q in %q", pattern, text)
	}
}

func mustNotMatch(t *testing.T, pattern, text string) {
	t.Helper()

	if regexp.MustCompile(pattern).MatchString(text) {
		t.Errorf("want no match for %q in %q", pattern, text)
	}
}

func equal[T comparable](t *testing.T, got, want T, msg string) {
	t.Helper()

	if got != want {
		t.Errorf("%s: got %v, want %v", msg, got, want)
	}
}

func TestCaptureProvenance(t *testing.T) {
	t.Run("records which boundary last wrote a key", func(t *testing.T) {
		c := NewCaptures(0, nil)
		c.Record("key", Input{}, "agent_start")
		got, _ := c.Resolve("key")
		equal(t, got.Source, "agent_start", "first source")
		c.Record("key", Input{}, "turn_start")
		got, _ = c.Resolve("key")
		equal(t, got.Source, "turn_start", "a re-record replaces the earlier source")
	})

	t.Run("names the closest match's boundary in a throw", func(t *testing.T) {
		c := NewCaptures(0, nil)
		c.Record("prefix-common-THE-REST", Input{}, "agent_start")

		_, err := c.ResolveOrDerive("prefix-common-WHO-ARE-YOU")
		if err == nil {
			t.Fatal("want error")
		}

		mustMatch(t, "recorded at agent_start", err.Error())
	})
}
