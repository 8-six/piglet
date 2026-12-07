package quota

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestSectionsListOnlyWhatHasData(t *testing.T) {
	if got := (*Data)(nil).Sections(); got != nil {
		t.Errorf("nil data has sections %v", got)
	}

	base := Data{Provider: "p", Windows: []Window{{Label: "5h"}}}

	full := base
	full.Credits = &Credits{Has: true}
	full.Models = []ModelLimit{{Model: "m"}}
	full.History = []Series{{Label: "tokens"}}
	full.Cache = &Cache{Read: 1}

	tests := []struct {
		name string
		data Data
		want []string
	}{
		{"windows only", base, []string{SectionWindows}},
		{"no windows is nothing", Data{Provider: "p"}, nil},
		{
			"everything", full,
			[]string{SectionWindows, SectionCredits, SectionModels, SectionHistory, SectionAnalytics},
		},
	}

	for _, tt := range tests {
		if got := tt.data.Sections(); !slices.Equal(got, tt.want) {
			t.Errorf("%s: Sections = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestPickFollowsTheProvider(t *testing.T) {
	codex := &Data{Provider: "openai-codex", UpdatedAt: 5, Windows: []Window{{Label: "5h"}}}
	claude := &Data{Provider: "anthropic", UpdatedAt: 9, Windows: []Window{{Label: "5h"}}}
	all := map[string]*Data{"openai-codex": codex, "anthropic": claude}

	tests := []struct {
		provider string
		want     *Data
	}{
		{"openai-codex", codex},
		{"anthropic", claude},
		{"openrouter", nil},
		{"", claude},
	}

	for _, tt := range tests {
		if got := Pick(all, tt.provider); got != tt.want {
			t.Errorf("Pick(%q) = %v, want %v", tt.provider, got, tt.want)
		}
	}
}

func TestDecodeToleratesMissingSections(t *testing.T) {
	var d Data

	err := json.Unmarshal([]byte(`{"provider":"p","windows":[{"label":"5h","used":3}],"spend":{"reached":true}}`), &d)
	if err != nil {
		t.Fatal(err)
	}

	if !d.Usable() || d.Spend == nil || !d.Spend.Reached || d.Spend.Limit != nil {
		t.Errorf("decoded %+v", d)
	}
}
