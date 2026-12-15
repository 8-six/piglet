package modelpicker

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

func TestNeighbourWrapsAroundTheCurrentModel(t *testing.T) {
	list := List{
		Current:   "b/two",
		Available: []Model{{Provider: "a", ID: "one"}, {Provider: "b", ID: "two"}, {Provider: "c", ID: "three"}},
	}

	tests := []struct {
		step int
		want string
	}{
		{1, "c/three"},
		{-1, "a/one"},
		{4, "c/three"},
	}

	for _, tt := range tests {
		got, ok := list.Neighbour(tt.step)
		if !ok || got.Value != tt.want {
			t.Errorf("Neighbour(%d) = %q, %v, want %q", tt.step, got.Value, ok, tt.want)
		}
	}

	if _, ok := (List{Available: list.Available[:1]}).Neighbour(1); ok {
		t.Error("a single model has a neighbour")
	}
}

func TestToggleAddsAndRemovesWithoutChangingTheInput(t *testing.T) {
	in := []string{"a/x"}

	added := Toggle(in, "b/y")
	if !slices.Equal(added, []string{"a/x", "b/y"}) || len(in) != 1 {
		t.Fatalf("added = %v, in = %v", added, in)
	}

	if got := Toggle(added, "a/x"); !slices.Equal(got, []string{"b/y"}) {
		t.Errorf("removed = %v", got)
	}
}

func TestPinnedModelsAreCycledFirst(t *testing.T) {
	list := List{
		Current: "openai/mini",
		Available: []Model{
			{Provider: "anthropic", ID: "opus"}, {Provider: "openai", ID: "mini"}, {Provider: "zeta", ID: "big"},
		},
		Pinned: []string{"zeta/big", "openai/mini"},
	}

	next, _ := list.Neighbour(1)
	if next.Value != "zeta/big" {
		t.Errorf("next after the first pinned = %q, want the other pinned one", next.Value)
	}

	list.Current = "zeta/big"

	next, _ = list.Neighbour(1)
	if next.Value != "anthropic/opus" {
		t.Errorf("next after the last pinned = %q, want the first unpinned", next.Value)
	}
}

func TestModelMetadataAndProviderFilter(t *testing.T) {
	list := List{Available: []Model{{
		Provider: "openai-codex", ProviderName: "OpenAI Codex", ID: "terra", Name: "Terra", ContextWindow: 272000,
	}}}

	entries := list.Entries("openai terra")
	if len(entries) != 1 || entries[0].Detail != "OpenAI Codex" || entries[0].Info != "272k terra" {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestDefaultModelIsProviderQualified(t *testing.T) {
	list := List{Default: "a/shared", Available: []Model{{Provider: "a", ID: "shared"}, {Provider: "b", ID: "shared"}}}
	entries := list.Entries("")

	if len(entries) != 2 || !entries[0].Default || entries[1].Default {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestEntriesMatchFuzzilyAndRankInsideTheProvider(t *testing.T) {
	l := List{Available: []Model{
		{Provider: "openai", ID: "gpt-5-mini", Name: "GPT-5 Mini"},
		{Provider: "openai", ID: "o4-mini-pro", Name: "O4 Mini Pro"},
		{Provider: "anthropic", ID: "claude-sonnet", Name: "Claude Sonnet"},
	}}

	got := l.Entries("gpt mini")
	if len(got) == 0 || got[0].Value != "openai/gpt-5-mini" {
		t.Fatalf("gpt mini = %+v, want GPT-5 Mini first", got)
	}

	minis := l.Entries("mini")
	titles := make([]string, 0, len(minis))

	for _, e := range minis {
		titles = append(titles, e.Title)
	}

	if len(titles) != 2 {
		t.Errorf("mini matched %v, want the two minis only", titles)
	}
}
