package pigtodo

import (
	"errors"
	"strings"
	"testing"
)

func args(items ...map[string]any) map[string]any {
	list := make([]any, len(items))
	for i, it := range items {
		list[i] = it
	}

	return map[string]any{"todos": list}
}

func todo(content, status string) map[string]any {
	return map[string]any{"content": content, "status": status, "activeForm": content + "ing"}
}

func TestParse_NamesTheProblem(t *testing.T) {
	t.Parallel()

	for name, in := range map[string]map[string]any{
		"must be a list": {},
		"is empty":       args(todo(" ", pending)),
		"status is":      args(todo("a", "doing")),
		"exactly one":    args(todo("a", inProgress), todo("b", inProgress)),
	} {
		_, err := parse(in)
		if !errors.Is(err, errArguments) || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestList_CountsAndCurrent(t *testing.T) {
	t.Parallel()

	l, err := parse(args(todo("a", completed), todo("b", inProgress)))
	if err != nil {
		t.Fatal(err)
	}

	done, total := l.counts()
	it, ok := l.current()

	if done != 1 || total != 2 || !l.open() || !ok || it.label() != "bing" {
		t.Errorf("counts %d/%d, current %+v %v", done, total, it, ok)
	}

	if got := (list{}).summary(); got != "To-do list cleared." {
		t.Errorf("empty summary = %q", got)
	}

	if !strings.Contains(l.summary(), "1/2 done") {
		t.Errorf("summary = %q", l.summary())
	}
}

func TestFromEntries_TakesTheLastSuccessfulCall(t *testing.T) {
	t.Parallel()

	result := func(isError bool, content string) map[string]any {
		return map[string]any{"message": map[string]any{
			"role": "toolResult", "toolName": toolName, "isError": isError,
			"details": args(todo(content, pending)),
		}}
	}

	l := fromEntries([]map[string]any{result(false, "old"), result(false, "new"), result(true, "failed")})
	if len(l.Items) != 1 || l.Items[0].Content != "new" {
		t.Errorf("list = %+v", l)
	}
}
