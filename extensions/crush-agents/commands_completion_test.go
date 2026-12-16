package crushagents

import "testing"

func TestCommandCompletionFiltersModes(t *testing.T) {
	a := newAgents()

	items, err := commandCompletion(a, SwitchCommand)("def")

	if err != nil || len(items) != 1 || items[0].Value != "default" {
		t.Fatalf("completion = %v, %v", items, err)
	}

	items, err = commandCompletion(a, SwitchCommand)("default")

	if err != nil || len(items) != 0 {
		t.Fatalf("exact completion = %v, %v", items, err)
	}

	items, err = commandCompletion(a, "unknown")("")

	if err != nil || len(items) != 0 {
		t.Fatalf("unknown completion = %v, %v", items, err)
	}
}
