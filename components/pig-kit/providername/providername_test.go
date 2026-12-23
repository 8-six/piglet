package providername

import "testing"

func TestOf(t *testing.T) {
	for id, want := range map[string]string{"openai-codex": "OpenAI Codex", "claude": "Claude", "my-proxy": ""} {
		if got := Of(id); got != want {
			t.Errorf("Of(%q) = %q, want %q", id, got, want)
		}
	}
}
