package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// A frame of the first screen on the terminal the design is for.
func BenchmarkSession_ComposeEmpty(b *testing.B) {
	s, _ := testSession(b)
	s.columns, s.rows = 210, 56
	s.theme = &fe.Theme{Name: "dark", Dark: true}
	s.recolor()
	withEditor(s, "")
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "footer", Index: 1, Node: fe.Footer{
		Model: "faux-1", Provider: "test-faux", Cwd: "/home/user/project", GitBranch: "main",
		ContextUsage: fe.ContextUsage{Tokens: 1200, ContextWindow: 128000, Percent: 0.9},
	}})

	b.ReportAllocs()

	for b.Loop() {
		s.compose()
	}
}
