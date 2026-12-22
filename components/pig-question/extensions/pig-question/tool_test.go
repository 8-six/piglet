package pigquestion

import "testing"

func TestTool_DescribesTheLimits(t *testing.T) {
	t.Parallel()

	def := tool()
	required, _ := def.Parameters[keyReq].([]any)

	if def.Name != "ask" || def.ExecutionMode != "sequential" || len(required) != 1 || required[0] != "questions" {
		t.Errorf("definition = %+v", def)
	}
}
