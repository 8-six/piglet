package chat

import (
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestSummarize_TargetAndDetailByTool(t *testing.T) {
	for _, tt := range []struct {
		card fe.ToolCard
		want summary
	}{
		{
			fe.ToolCard{Name: toolRead, Status: fe.ToolDone, Output: "a\nb\n\n[more]", Arguments: map[string]any{
				"path": "f", "offset": float64(3), "limit": float64(2),
			}},
			summary{target: "f:3-4", detail: "2 lines"},
		},
		{
			fe.ToolCard{Name: toolEdit, Status: fe.ToolDone, Result: []string{"+++ b", "+x", "-y"}, Arguments: map[string]any{
				"file_path": "f",
			}},
			summary{target: "f", added: 1, gone: 1},
		},
		{
			fe.ToolCard{
				Name: toolBash, Status: fe.ToolError, Elapsed: time.Second, Output: "exited with code 2.",
				Arguments: map[string]any{"command": "c"},
			},
			summary{target: "c", detail: "exit 2 in 1s"},
		},
		{
			fe.ToolCard{Name: toolRead, Status: fe.ToolError, Output: "no such file", Arguments: map[string]any{"path": "f"}},
			summary{target: "f"},
		},
		{
			fe.ToolCard{Name: toolRead, Status: fe.ToolDone, Output: "Read image file [image/png]", Arguments: map[string]any{
				"path": "f",
			}},
			summary{target: "f", detail: "image"},
		},
		{
			fe.ToolCard{Name: toolGrep, Status: fe.ToolDone, Output: "No matches found", Arguments: map[string]any{
				"pattern": "p",
			}},
			summary{target: "p", detail: "no matches"},
		},
		{
			fe.ToolCard{Name: toolFind, Status: fe.ToolRunning, Arguments: map[string]any{"pattern": "p"}},
			summary{target: "p"},
		},
	} {
		if got := summarize(tt.card); got != tt.want {
			t.Errorf("%s = %+v, want %+v", tt.card.Name, got, tt.want)
		}
	}

	if exitCode("exited with code x") != "" || bashDetail(fe.ToolCard{Status: fe.ToolError}) != "failed" {
		t.Error("a missing code is made up")
	}
}
