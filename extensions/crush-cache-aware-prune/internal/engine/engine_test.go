package engine

import (
	"strings"
	"testing"
	"time"
)

func messages(size int, steps ...string) []any {
	var out []any

	for _, step := range steps {
		if step == "u" {
			out = append(out, map[string]any{"role": "user", "content": "do it"})

			continue
		}

		parts := strings.Split(step, ":")
		id, tool, path := parts[1], parts[2], parts[3]
		failed := len(parts) > 4 && parts[4] == "err"
		args := map[string]any{"path": path}

		if tool == "read" && strings.HasSuffix(path, "#part") {
			args = map[string]any{"path": strings.TrimSuffix(path, "#part"), "offset": 10}
		}

		out = append(out,
			map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "toolCall", "id": id, "name": tool, "arguments": args},
			}},
			map[string]any{
				"role": "toolResult", "toolCallId": id, "toolName": tool, "isError": failed,
				"content": []any{map[string]any{"type": "text", "text": strings.Repeat("x", size)}},
			},
		)
	}

	return out
}

func engineSetup() (*conversation, Settings, profile) {
	return index(messages(4000, "u", "c:a:grep:x", "c:b:grep:x", "u")), quick(),
		resolve(Model{Provider: "anthropic", ID: "claude-sonnet-4-6"}, 0)
}

//nolint:cyclop // one scenario, step by step
func TestRunWaitsWhileWarmAndAppliesWhenCold(t *testing.T) {
	c, s, p := engineSetup()
	l := newLedger()

	warm := run(c, s, l, p, moment{Since: time.Minute}, true)
	if warm.Verdict.Apply || len(warm.Replace) != 0 || len(warm.Fresh) != 1 {
		t.Fatalf("warm: %+v", warm)
	}

	cold := run(c, s, l, p, moment{Since: time.Hour}, true)
	if !cold.Verdict.Apply || cold.Verdict.Warm || len(cold.Replace) != 1 || cold.Removed[kindDuplicate] <= 0 {
		t.Fatalf("cold: %+v", cold)
	}

	// Once applied, a warm request re-applies it with the same text.
	l.apply(cold.Fresh, cold.FreshKinds)

	again := run(c, s, l, p, moment{Since: time.Minute}, true)

	at := c.ByID["a"].Result
	if len(again.Replace) != 1 || len(again.Fresh) != 0 || again.Replace[at] != cold.Replace[at] {
		t.Fatalf("re-apply: %+v", again)
	}

	// Paused: applied prunes stay, nothing new is decided.
	paused := run(c, s, l, p, moment{Since: time.Hour}, false)
	if len(paused.Replace) != 1 || paused.Verdict.Reason != "" {
		t.Fatalf("paused: %+v", paused)
	}
}

func TestProtectedToolKeepsItsOutputEvenWhenApplied(t *testing.T) {
	c, s, p := engineSetup()
	l := newLedger()

	l.apply(map[string]string{"a": "x"}, map[string]string{"a": kindCompress})

	s.Protect.Tools = []string{"grep"}

	if plan := run(c, s, l, p, moment{}, false); len(plan.Replace) != 0 {
		t.Errorf("a protected tool must keep its output: %+v", plan)
	}
}
