package subcommand

import (
	"errors"
	"strings"
	"testing"
)

var errList = errors.New("no list")

func TestCompletions_OffersNamesThenArguments(t *testing.T) {
	complete := Completions([]Command{
		{Name: "list", Description: "List"},
		{Name: "stop", Description: "Stop", Args: func() ([]Item, error) {
			return []Item{{"job-1", "sleep"}, {"job-2", "make"}, {"job-22", "test"}}, nil
		}},
		{Name: "edit", Args: Free},
		{Name: "fast", Args: Fixed("on", "off")},
		{Name: "bad", Args: func() ([]Item, error) { return nil, errList }},
	})

	for prefix, want := range map[string]string{
		"": "list|stop |edit |fast |bad ", "S": "stop ", "list": "", "list x": "", "nope x": "",
		"stop ": "stop job-1|stop job-2|stop job-22", "stop JOB-2": "", "stop j": "stop job-1|stop job-2|stop job-22",
		"edit x": "", "fast of": "fast off",
	} {
		items, err := complete(prefix)
		if err != nil {
			t.Fatal(err)
		}

		values := make([]string, len(items))
		for i, item := range items {
			values[i] = item.Value
		}

		if got := strings.Join(values, "|"); got != want {
			t.Errorf("Completions(%q) = %q, want %q", prefix, got, want)
		}
	}

	_, err := complete("bad ")
	if !errors.Is(err, errList) {
		t.Errorf("error = %v", err)
	}
}

func TestSplit_SeparatesTheRest(t *testing.T) {
	if name, rest := Split("  stop   job 1 "); name != "stop" || rest != "job 1" {
		t.Errorf("Split = %q, %q", name, rest)
	}
}
