package crushtodo

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
)

func todoCall(content, status string) map[string]any {
	return map[string]any{"content": content, "status": status, "activeForm": content + "…"}
}

func TestToolWritesTheListOverTheWire(t *testing.T) {
	h := hosttest.Serve(t, Extension())

	res := h.Tool(toolName, map[string]any{"todos": []any{todoCall("Plan", completed), todoCall("Write", inProgress)}})
	if res.Error != nil {
		t.Fatalf("tool failed: %s", res.Error.Message)
	}

	var result struct {
		Content string `json:"content"`
		Details list   `json:"details"`
	}

	err := json.Unmarshal(res.Result, &result)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(result.Content, "(1/2 done)") || len(result.Details.Items) != 2 {
		t.Errorf("result = %+v, want the summary and the list as details", result)
	}

	if lists := published(t, h); len(lists) != 1 || len(lists[0].Items) != 2 {
		t.Errorf("published = %+v, want the new list", lists)
	}
}

func TestToolRefusesBadListsAndKeepsTheOldOne(t *testing.T) {
	tests := []struct {
		name  string
		todos any
		want  string
	}{
		{"not a list", "nope", "todos must be a list"},
		{"empty content", []any{todoCall(" ", pending)}, "content is empty"},
		{"unknown status", []any{todoCall("A", "later")}, "status is"},
		{"two in progress", []any{todoCall("A", inProgress), todoCall("B", inProgress)}, "exactly one"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := hosttest.Serve(t, Extension())

			res := h.Tool(toolName, map[string]any{"todos": tt.todos})
			if res.Error != nil && !strings.Contains(res.Error.Message, tt.want) {
				t.Fatalf("error = %q, want %q", res.Error.Message, tt.want)
			}

			if res.Error == nil && !strings.Contains(string(res.Result), tt.want) {
				t.Fatalf("result = %s, want an error naming %q", res.Result, tt.want)
			}

			if lists := published(t, h); len(lists) != 0 {
				t.Errorf("published = %+v, want nothing for a refused list", lists)
			}
		})
	}
}
