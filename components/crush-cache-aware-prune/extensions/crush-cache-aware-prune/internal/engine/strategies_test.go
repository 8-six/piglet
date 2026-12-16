//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"slices"
	"testing"
)

func found(s Settings, steps ...string) map[string]reason {
	return find(index(testMessages(4000, steps...)), s)
}

func TestDedupeKeepsLatest(t *testing.T) {
	got := found(testSettings(), "u", "c:a:grep:x", "u", "c:b:grep:x", "u")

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
			"whole read or write supersedes, an edit does not", testSettings(),
			[]string{
				"u", "c:a:read:f.go#part", "c:b:read:f.go", "u", "c:c:read:g.go", "c:d:write:g.go", "u", "c:e:read:h.go",
				"c:f:edit:h.go", "u",
			},
			map[string]reason{"a": reasonSuperseded, "c": reasonSuperseded},
		},
		{
			"an old failure goes", testSettings(),
			[]string{"u", "c:a:bash:x:err", "u", "u", "u", "u", "u"},
			map[string]reason{"a": reasonFailed},
		},
		{"a recent failure stays", testSettings(), []string{"u", "c:a:bash:x:err", "u", "u"}, map[string]reason{}},
		{
			"protected paths and tools stay", testSettings(func(s *Settings) { s.Protect.Paths = []string{"docs/**"} }),
			[]string{"u", "c:a:read:docs/a/b.md", "c:b:read:docs/a/b.md", "c:c:write:x", "c:d:write:x", "u"},
			map[string]reason{},
		},
		{
			"a switched-off strategy finds nothing", testSettings(func(s *Settings) { s.Strategies.Dedupe = false }),
			[]string{"u", "c:a:grep:x", "c:b:grep:x", "u"},
			map[string]reason{},
		},
		{
			"superseded off and errors off", testSettings(func(s *Settings) {
				s.Strategies.Superseded = false
				s.Strategies.Errors = false
			}),
			[]string{"u", "c:a:grep:x", "u", "c:b:grep:x", "u"},
			map[string]reason{"a": reasonDuplicate},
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
	got := find(index(testMessages(100, "u", "c:a:grep:x", "c:b:grep:x", "u")), testSettings())
	if len(got) != 0 {
		t.Errorf("got %v, want results below minTokens left alone", got)
	}
}

func TestProtectedToolsAreRegisteredInTheSession(t *testing.T) {
	// stock PiG built-ins plus pig-crush's declared extension tools; tests fail if a protected name is not registered
	// in this running session (stock PiG has no subagent tools, so the stale crush_agent_* names were removed).
	registered := map[string]bool{
		"read": true, "bash": true, "powershell": true, "edit": true, "write": true, "grep": true, "find": true,
		"ls": true, "ask": true, "todo": true, "agent": true, "goal": true, CompressTool: true,
	}

	names := ProtectedTools()
	if missing := MissingProtectedTools(names, registered); len(missing) != 0 {
		t.Fatalf("protected tools not registered in the session: %v", missing)
	}

	for _, name := range []string{"crush_agent_status", "crush_agent_steer", "crush_agent_stop"} {
		if slices.Contains(names, name) {
			t.Errorf("stale unregistered tool %s must not be protected", name)
		}
	}

	if got := MissingProtectedTools([]string{"missing_tool"}, registered); len(got) != 1 || got[0] != "missing_tool" {
		t.Fatalf("MissingProtectedTools = %v", got)
	}

	all := Defaults().ProtectedToolNames()
	if !slices.Contains(all, "edit") || !slices.Contains(all, CompressTool) {
		t.Fatalf("protected names = %v", all)
	}
}

func TestProtectedToolsAndPathsAreNeverPruned(t *testing.T) {
	names := ProtectedTools()

	for _, name := range names {
		s := testSettings(func(s *Settings) {
			s.Strategies.DedupeTools = append(slices.Clone(s.Strategies.DedupeTools), name)
		})

		got := found(s, "u", "c:a:"+name+":x", "u", "c:b:"+name+":x", "u")
		if len(got) != 0 {
			t.Errorf("protected %s was pruned: %v", name, got)
		}
	}

	s := testSettings(func(s *Settings) {
		s.Protect.Tools = []string{"grep"}
	})
	if got := found(s, "u", "c:a:grep:x", "u", "c:b:grep:x", "u"); len(got) != 0 {
		t.Errorf("custom protected tool was pruned: %v", got)
	}

	s = testSettings(func(s *Settings) {
		s.Protect.Paths = []string{"secrets/**", "*.key"}
	})

	steps := []string{
		"u", "c:a:read:secrets/a.txt", "u", "c:b:read:secrets/a.txt", "u",
		"u", "c:c:read:server.key", "u", "c:d:read:server.key", "u",
	}
	if got := found(s, steps...); len(got) != 0 {
		t.Errorf("protected path was pruned: %v", got)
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

	if protectedPath("", []string{"*"}) || protectedPath("src/a.go", nil) {
		t.Fatal("empty path or no globs should not match")
	}
}
