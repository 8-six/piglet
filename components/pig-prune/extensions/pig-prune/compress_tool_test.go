package pigprune

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

//nolint:cyclop // checks every field of the tool definition
func TestCompressTool_DescriptionAndSchema(t *testing.T) {
	state := engine.NewState()
	def := compressTool(state)

	if def.Name != engine.CompressTool || def.Label != "Compress" || def.Description == "" || def.PromptSnippet == "" {
		t.Fatalf("definition = %+v", def)
	}

	for _, want := range []string{"compress", "summary", "queue", "protected", "Paths", "line numbers"} {
		if !strings.Contains(strings.ToLower(def.Description), strings.ToLower(want)) {
			t.Errorf("description missing %q", want)
		}
	}

	guidelines := strings.Join(def.PromptGuidelines, "\n")
	if !strings.Contains(guidelines, engine.CompressTool) || !strings.Contains(guidelines, "edit") {
		t.Errorf("guidelines = %q", guidelines)
	}

	props, _ := def.Parameters["properties"].(map[string]any)
	for _, key := range []string{"tool_call_ids", "summary"} {
		field, _ := props[key].(map[string]any)
		if field == nil || field["description"] == "" || field["type"] == "" {
			t.Errorf("parameter %s = %v", key, field)
		}
	}

	required, _ := def.Parameters["required"].([]any)
	if len(required) != 2 {
		t.Errorf("required = %v", required)
	}
}

func TestCompressMessage_SaysWhatHappened(t *testing.T) {
	applied := compressMessage(engine.CompressResult{Applied: 2})
	if !strings.Contains(applied, "Compressed the output of 2 tool call(s)") {
		t.Fatalf("applied = %q", applied)
	}

	warm := compressMessage(engine.CompressResult{Applied: 1, Warm: true})
	if !strings.Contains(warm, "warm cache") {
		t.Fatalf("warm = %q", warm)
	}

	queued := compressMessage(engine.CompressResult{
		Queued: 2, Ignored: []engine.Ignored{{ID: "x", Reason: "protected tool or path"}},
	})
	if !strings.Contains(queued, "Queued compression of 2") || !strings.Contains(queued, "x (protected tool or path)") {
		t.Fatalf("queued = %q", queued)
	}

	if got := compressMessage(engine.CompressResult{}); got != "Nothing was compressed." {
		t.Fatalf("empty = %q", got)
	}
}
