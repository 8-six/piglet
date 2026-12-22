package convert

import (
	"strings"
	"testing"
)

func TestRenderSkillsBlock_HidesEscapesAndRewrites(t *testing.T) {
	skills := []map[string]any{
		{"name": "a<b", "description": `"q" & 'r'`, "filePath": "/s/SKILL.md"},
		{"name": "secret", "disableModelInvocation": true},
	}

	block, ok := RenderSkillsBlock(skills, "mcp")
	if !ok || strings.Contains(block, "secret") {
		t.Fatalf("block = %q, %v", block, ok)
	}

	for _, want := range []string{"a&lt;b", "&quot;q&quot; &amp; &apos;r&apos;", "(" + MCPToolPrefix + "read)"} {
		if !strings.Contains(block, want) {
			t.Errorf("block lacks %q:\n%s", want, block)
		}
	}

	native, _ := RenderSkillsBlock(skills, "native")
	if strings.Contains(native, MCPToolPrefix) {
		t.Error("the native read tool was renamed")
	}

	for _, tt := range []struct {
		skills []map[string]any
		tool   string
	}{{skills, "none"}, {nil, "mcp"}, {skills[1:], "mcp"}} {
		_, ok = RenderSkillsBlock(tt.skills, tt.tool)
		if ok {
			t.Errorf("RenderSkillsBlock(%v, %q) rendered", tt.skills, tt.tool)
		}
	}
}
