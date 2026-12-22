package pigtodo

import "testing"

func TestTool_RequiresTheWholeList(t *testing.T) {
	t.Parallel()

	def := tool(&app{})
	required, _ := def.Parameters["required"].([]any)

	if def.Name != toolName || def.ExecutionMode != "sequential" || len(required) != 1 || required[0] != "todos" {
		t.Errorf("definition = %+v", def)
	}
}
