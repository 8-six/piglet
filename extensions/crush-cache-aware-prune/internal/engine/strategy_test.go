package engine

import (
	"testing"
)

func found(s Settings, steps ...string) map[string]reason {
	return find(index(messages(4000, steps...)), s)
}

// quick is the defaults with only the latest user turn protected, so short conversations have something to prune.
func quick(change ...func(*Settings)) Settings {
	s := Defaults()
	s.Protect.RecentTurns = 1

	for _, f := range change {
		f(&s)
	}

	return s
}

func TestDedupeKeepsLatest(t *testing.T) {
	got := found(quick(), "u", "c:a:grep:x", "u", "c:b:grep:x", "u")

	if got["a"] != reasonDuplicate {
		t.Errorf("a = %q, want duplicate", got["a"])
	}

	if _, ok := got["b"]; ok {
		t.Error("the latest call must stay")
	}
}

func TestStrategies(t *testing.T) {
	tests := []struct {
		name  string
		s     Settings
		steps []string
		want  map[string]reason
	}{
		{"recent turns are protected", Defaults(), []string{"u", "c:a:grep:x", "c:b:grep:x"}, map[string]reason{}},
		{
			"whole read or write supersedes, an edit does not", quick(),
			[]string{
				"u", "c:a:read:f.go#part", "c:b:read:f.go", "u", "c:c:read:g.go", "c:d:write:g.go", "u", "c:e:read:h.go",
				"c:f:edit:h.go", "u",
			},
			map[string]reason{"a": reasonSuperseded, "c": reasonSuperseded},
		},
		{
			"an old failure goes", quick(),
			[]string{"u", "c:a:bash:x:err", "u", "u", "u", "u", "u"},
			map[string]reason{"a": reasonFailed},
		},
		{"a recent failure stays", quick(), []string{"u", "c:a:bash:x:err", "u", "u"}, map[string]reason{}},
		{
			"protected paths and tools stay", quick(func(s *Settings) { s.Protect.Paths = []string{"docs/**"} }),
			[]string{"u", "c:a:read:docs/a/b.md", "c:b:read:docs/a/b.md", "c:c:write:x", "c:d:write:x", "u"},
			map[string]reason{},
		},
		{
			"a switched-off strategy finds nothing", quick(func(s *Settings) { s.Strategies.Dedupe = false }),
			[]string{"u", "c:a:grep:x", "c:b:grep:x", "u"},
			map[string]reason{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := found(tt.s, tt.steps...)
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}

			for id, r := range tt.want {
				if got[id] != r {
					t.Errorf("%s = %q, want %q", id, got[id], r)
				}
			}
		})
	}
}

func TestSmallResultsStay(t *testing.T) {
	got := find(index(messages(100, "u", "c:a:grep:x", "c:b:grep:x", "u")), quick())
	if len(got) != 0 {
		t.Errorf("got %v, want results below minTokens left alone", got)
	}
}

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern, name string
		want          bool
	}{
		{"*.md", "a/b/c.md", true},
		{"docs/**", "docs/a/b.md", true},
		{"docs/**/*.md", "docs/x.md", true},
		{"docs/*.md", "docs/a/b.md", false},
		{"src/**", "lib/a.go", false},
	}

	for _, tt := range tests {
		if got := match(tt.pattern, tt.name); got != tt.want {
			t.Errorf("match(%q, %q) = %v", tt.pattern, tt.name, got)
		}
	}
}
