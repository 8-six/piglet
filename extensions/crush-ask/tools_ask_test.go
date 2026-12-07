package crushask

import (
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestToolRejectsInvalidArguments(t *testing.T) {
	def := tool()
	if def.Name != "ask" || def.ExecutionMode != "sequential" {
		t.Fatalf("tool = %#v", def)
	}

	got, err := def.Execute(sdk.Context{}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}

	result, ok := got.(sdk.ToolResult)
	if !ok || !result.IsError {
		t.Fatalf("result = %#v", got)
	}
}
