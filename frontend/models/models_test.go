package models

import (
	"slices"
	"testing"
)

func titles(entries []Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Detail + "/" + e.Title
	}

	return out
}

func TestEntriesOrderFilterAndMarkCurrent(t *testing.T) {
	list := List{
		Current: "openai/gpt-5",
		Available: []Model{
			{Provider: "openai", ID: "gpt-5", Name: "GPT-5"},
			{Provider: "anthropic", ID: "opus", Name: "Opus"},
			{Provider: "anthropic", ID: "haiku"},
			{Provider: "openai", ID: "mini", Name: "GPT Mini"},
		},
	}

	tests := []struct {
		name   string
		list   List
		query  string
		want   []string
		active string
	}{
		{
			name: "by provider then name", list: list,
			want:   []string{"anthropic/haiku", "anthropic/Opus", "openai/GPT Mini", "openai/GPT-5"},
			active: "openai/gpt-5",
		},
		{name: "filter by word", list: list, query: "gpt mini", want: []string{"openai/GPT Mini"}},
		{name: "filter by provider", list: list, query: "ANTHROPIC", want: []string{"anthropic/haiku", "anthropic/Opus"}},
		{name: "no match", list: list, query: "zzz", want: []string{}},
		{
			name: "pinned come first", query: "",
			list: List{Available: list.Available, Pinned: []string{"openai/mini"}},
			want: []string{"openai/GPT Mini", "anthropic/haiku", "anthropic/Opus", "openai/GPT-5"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.list.Entries(tt.query)
			if !slices.Equal(titles(got), tt.want) {
				t.Errorf("entries = %q, want %q", titles(got), tt.want)
			}

			for _, e := range got {
				if e.Current != (e.Value == tt.active) {
					t.Errorf("%s: Current = %v", e.Value, e.Current)
				}

				if (e.Tag == PinnedTag) != slices.Contains(tt.list.Pinned, e.Value) {
					t.Errorf("%s: tag %q does not follow the pinned list", e.Value, e.Tag)
				}
			}
		})
	}
}

func TestLevelEntries(t *testing.T) {
	list := List{Thinking: "xhigh", Levels: []string{"off", "low", "high", "xhigh"}}

	got := list.LevelEntries("")
	if len(got) != 4 || got[3].Title != "X-High" || !got[3].Current || got[0].Current {
		t.Errorf("levels = %+v", got)
	}

	if got := list.LevelEntries("hi"); len(got) != 2 {
		t.Errorf("filter hi = %+v, want high and xhigh", got)
	}

	if got := (List{}).LevelEntries(""); len(got) != 0 {
		t.Errorf("a list with no levels gave %+v", got)
	}
}
