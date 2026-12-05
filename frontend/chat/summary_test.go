package chat

import (
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestSummarize(t *testing.T) {
	tests := []struct {
		name string
		card fe.ToolCard
		want summary
	}{
		{
			name: "read with a range",
			card: fe.ToolCard{
				Name: "read", Status: fe.ToolDone, Output: "a\nb\nc\n\n[40 more lines in file.]",
				Arguments: map[string]any{"path": "main.go", "offset": 1.0, "limit": 80.0},
			},
			want: summary{target: "main.go:1-80", detail: "3 lines"},
		},
		{
			name: "read from an offset",
			card: fe.ToolCard{Name: "read", Output: "x", Arguments: map[string]any{"path": "a.go", "offset": 20.0}},
			want: summary{target: "a.go:20-", detail: "1 line"},
		},
		{
			name: "grep matches",
			card: fe.ToolCard{Name: "grep", Output: "a:1\nb:2", Arguments: map[string]any{"pattern": "TODO"}},
			want: summary{target: "TODO", detail: "2 matches"},
		},
		{
			name: "ls entries",
			card: fe.ToolCard{Name: "ls", Output: "a\nb\nc", Arguments: map[string]any{}},
			want: summary{target: ".", detail: "3 entries"},
		},
		{
			name: "bash ok",
			card: fe.ToolCard{
				Name: "bash", Status: fe.ToolDone, Elapsed: 3200 * time.Millisecond,
				Arguments: map[string]any{"command": "go test ./..."},
			},
			want: summary{target: "go test ./...", detail: "ok in 3.2s"},
		},
		{
			name: "bash failure with a code",
			card: fe.ToolCard{
				Name: "bash", Status: fe.ToolError, Output: "boom\n\nCommand exited with code 2",
				Arguments: map[string]any{"command": "make"},
			},
			want: summary{target: "make", detail: "exit 2"},
		},
		{
			name: "edit counts the diff",
			card: fe.ToolCard{
				Name: "edit", Arguments: map[string]any{"path": "foo.go"},
				Diff: &fe.Diff{Text: "--- a\n+++ b\n@@ -1 +1 @@\n+one\n+two\n-three\n context"},
			},
			want: summary{target: "foo.go", added: 2, gone: 1},
		},
		{
			name: "write counts the content",
			card: fe.ToolCard{Name: "write", Arguments: map[string]any{"path": "n.txt", "content": "a\nb\nc\n"}},
			want: summary{target: "n.txt", added: 3},
		},
		{
			name: "running shows no detail",
			card: fe.ToolCard{
				Name: "bash", Status: fe.ToolRunning, Elapsed: time.Second,
				Arguments: map[string]any{"command": "sleep 9"},
			},
			want: summary{target: "sleep 9"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := summarize(tt.card); got != tt.want {
				t.Errorf("summarize = %+v, want %+v", got, tt.want)
			}
		})
	}
}
