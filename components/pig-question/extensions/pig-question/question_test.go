package pigquestion

import (
	"errors"
	"strings"
	"testing"
)

// call builds the arguments of an ask call with one question of the given header and option labels.
func call(header string, labels ...string) map[string]any {
	options := make([]any, len(labels))
	for i, label := range labels {
		options[i] = map[string]any{"label": label}
	}

	return map[string]any{"questions": []any{
		map[string]any{"question": "Which?", "header": header, "options": options},
	}}
}

func TestParse_NamesTheProblem(t *testing.T) {
	t.Parallel()

	for want, in := range map[string]map[string]any{
		"1 to 4 questions": {},
		"header":           call(strings.Repeat("x", maxHeader+1), "a", "b"),
		"2 to 4 options":   call("H", "a"),
		"label":            call("H", "a", ""),
	} {
		_, err := parse(in)
		if !errors.Is(err, errArguments) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

func TestResult_ListsEveryAnswer(t *testing.T) {
	t.Parallel()

	got := result([]answer{{Question: "A?", Choices: []string{"x", "y"}, Other: "z"}, {Question: "B?"}})
	want := "The user answered:\n- \"A?\": x, y, z\n- \"B?\": (no answer)"

	if got != want {
		t.Errorf("result = %q", got)
	}
}
