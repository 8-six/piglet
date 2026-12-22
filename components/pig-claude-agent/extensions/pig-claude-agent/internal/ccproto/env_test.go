package ccproto

import (
	"slices"
	"testing"
)

func TestBuildEnv_StripsAndSets(t *testing.T) {
	env := BuildEnv(
		[]string{"PATH=/bin", "DEBUG=1", "GONE=1", "CLAUDE_PID=7"},
		Options{Env: []string{"GONE=", "ADDED=2"}},
	)

	for _, kv := range []string{
		"PATH=/bin", "ADDED=2", "CLAUDE_PID=7", "CLAUDE_CODE_ENTRYPOINT=sdk-ts", "PI_CODING_AGENT=true",
		"DISABLE_AUTO_COMPACT=1", "CLAUDE_CODE_SDK_READS_SESSION_STATE=1",
	} {
		if !slices.Contains(env, kv) {
			t.Errorf("env lacks %s", kv)
		}
	}

	for _, kv := range []string{"DEBUG=1", "GONE=1", "GONE="} {
		if slices.Contains(env, kv) {
			t.Errorf("env keeps %s", kv)
		}
	}
}

func TestBuildEnv_DropsTheParentSessionInsideClaudeCode(t *testing.T) {
	env := BuildEnv([]string{"CLAUDECODE=1", "CLAUDE_PID=7", "CLAUDE_CODE_ENTRYPOINT=cli"}, Options{})

	if slices.Contains(env, "CLAUDE_PID=7") || slices.Contains(env, "CLAUDE_CODE_ENTRYPOINT=cli") {
		t.Errorf("parent session leaked: %v", env)
	}
}

func TestBuildInitialize_OmitsUnsetFields(t *testing.T) {
	want := `{"request_id":"r","type":"control_request","request":{"subtype":"initialize"}}`
	if got := string(BuildInitialize(Options{}, "r")); got != want {
		t.Errorf("initialize = %s", got)
	}

	got := string(BuildInitialize(Options{SystemPromptSet: true, Skills: []string{}, AppendSystemPrompt: "<a>"}, "r"))
	want = `{"request_id":"r","type":"control_request","request":{"subtype":"initialize","systemPrompt":[""],` +
		`"appendSystemPrompt":"<a>","skills":[]}}`

	if got != want {
		t.Errorf("initialize = %s", got)
	}
}
