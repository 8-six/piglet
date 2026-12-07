package permission

import "testing"

func TestEvaluate(t *testing.T) {
	tests := []struct {
		name   string
		policy Policy
		tool   string
		input  map[string]any
		want   Action
	}{
		{"empty policy allows", Policy{}, "read", nil, Allow},
		{"matching deny", Policy{Rules: []Rule{{Tool: "bash", Action: Deny}}}, "bash", nil, Deny},
		{"other tool is untouched", Policy{Rules: []Rule{{Tool: "bash", Action: Deny}}}, "read", nil, Allow},
		{"tool names ignore case", Policy{Rules: []Rule{{Tool: "BASH", Action: Ask}}}, "bash", nil, Ask},
		{"tool glob", Policy{Rules: []Rule{{Tool: "mcp_*", Action: Deny}}}, "mcp_github_push", nil, Deny},
		{
			"last matching rule wins",
			Policy{Rules: []Rule{{Tool: "*", Action: Deny}, {Tool: "read", Action: Allow}}},
			"read", nil, Allow,
		},
		{
			"pattern needs a subject",
			Policy{Rules: []Rule{{Tool: "bash", Pattern: "rm *", Action: Deny}}},
			"bash",
			map[string]any{},
			Allow,
		},
		{
			"pattern matches the subject",
			Policy{Rules: []Rule{{Tool: "bash", Pattern: "rm *", Action: Deny}}},
			"bash",
			map[string]any{"command": "rm -rf x"},
			Deny,
		},
		{
			"pattern misses another subject",
			Policy{Rules: []Rule{{Tool: "bash", Pattern: "rm *", Action: Deny}}},
			"bash",
			map[string]any{"command": "ls"},
			Allow,
		},
		{
			"a parent deny wins over an allow",
			Policy{Rules: []Rule{{Tool: "*", Action: Allow}}}.Intersect(Policy{Rules: []Rule{{Tool: "bash", Action: Deny}}}),
			"bash", nil, Deny,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.policy.Evaluate(tt.tool, tt.input).Action; got != tt.want {
				t.Errorf("Evaluate(%q) = %q, want %q", tt.tool, got, tt.want)
			}
		})
	}
}
