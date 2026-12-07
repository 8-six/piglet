package crushbash

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/jobs"
	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/settings"
)

func TestBackgroundStartResult(t *testing.T) {
	r := jobs.New(20)

	j, err := r.Start(filepath.Join(t.TempDir(), "logs"), t.TempDir(), "printf hello", true)
	if err != nil {
		t.Fatal(err)
	}

	result := started(j)
	if !strings.Contains(result, j.ID) || !strings.Contains(result, j.LogPath) {
		t.Fatalf("result = %q", result)
	}

	<-j.Done()
}

func TestForegroundTimeout(t *testing.T) {
	for _, ui := range []bool{true, false} {
		t.Run(map[bool]string{true: "ui", false: "headless"}[ui], func(t *testing.T) {
			r := jobs.New(20)

			j, err := r.Start(filepath.Join(t.TempDir(), "logs"), t.TempDir(), "sleep 5", false)
			if err != nil {
				t.Fatal(err)
			}

			result, err := follow(sdk.Context{}, j, time.Millisecond, ui)
			if ui {
				if err != nil || !strings.Contains(result, j.ID) || !j.Snapshot().Background {
					t.Fatalf("result %q error %v", result, err)
				}

				j.Stop(time.Millisecond)
			} else if !errors.Is(err, errTimeout) {
				t.Fatalf("error = %v", err)
			}

			<-j.Done()
		})
	}
}

func TestFinishedMatchesTheBuiltInResult(t *testing.T) {
	tests := []struct {
		name    string
		command string
		output  sdk.TruncationResult
		want    string
	}{
		{name: "clean exit adds nothing", command: "true", output: sdk.TruncationResult{Content: "1\n2"}, want: "1\n2"},
		{name: "empty output", command: "true", output: sdk.TruncationResult{}, want: "(no output)"},
		{
			name: "failure footer", command: "exit 2", output: sdk.TruncationResult{Content: "boom"},
			want: "boom\n\nCommand exited with code 2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := jobs.New(20)

			j, err := r.Start(filepath.Join(t.TempDir(), "logs"), t.TempDir(), tt.command, true)
			if err != nil {
				t.Fatal(err)
			}

			<-j.Done()

			if got := finished(j, tt.output); got != tt.want {
				t.Errorf("finished = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBashBackgroundParameter(t *testing.T) {
	tool := bashTool(jobs.New(10))

	props, ok := tool.Parameters["properties"].(map[string]any)
	if !ok {
		t.Fatal("missing properties")
	}

	if _, ok := props["background"]; !ok {
		t.Fatal("missing background parameter")
	}

	if _, ok := props["run_in_background"]; ok {
		t.Fatal("obsolete parameter")
	}
}

func TestBackgroundRequest(t *testing.T) {
	for _, tt := range []struct {
		params map[string]any
		want   bool
	}{
		{map[string]any{}, false},
		{map[string]any{"background": true}, true},
		{map[string]any{"background": false}, false},
		{map[string]any{"run_in_background": true}, false},
	} {
		if got := backgroundRequested(tt.params); got != tt.want {
			t.Errorf("backgroundRequested(%v) = %v", tt.params, got)
		}
	}
}

func TestBashRunsAForegroundCommand(t *testing.T) {
	agentDir(t)

	h := hosttest.Serve(t, Extension())

	got := textResult(t, h.Tool(bashName, map[string]any{"command": "printf hello"}))
	if got != "hello" {
		t.Errorf("result = %q, want the command's output", got)
	}

	got = textResult(t, h.Tool(bashName, map[string]any{"command": "echo boom; exit 4"}))
	if !strings.Contains(got, "boom") || !strings.Contains(got, "Command exited with code 4") {
		t.Errorf("result = %q, want the output and the exit code", got)
	}
}

func TestBashRefusesAMissingCommand(t *testing.T) {
	agentDir(t)

	res := hosttest.Serve(t, Extension()).Tool(bashName, map[string]any{})
	if res.Error == nil || !strings.Contains(res.Error.Message, errCommand.Error()) {
		t.Fatalf("error = %+v, want %q", res.Error, errCommand)
	}
}

func TestBackgroundJobReportsItsCompletion(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		wantTurn string
	}{
		{"starts a turn by default", "", `"triggerTurn":true`},
		{"stays quiet when the setting says so", `{"notifyTurn":false}`, `"triggerTurn":false`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := agentDir(t)

			writeSettings(t, dir, tt.settings)

			h := hosttest.Serve(t, Extension())

			got := textResult(t, h.Tool(bashName, map[string]any{"command": "printf done", "background": true}))
			if !strings.HasPrefix(got, "Started background job ") {
				t.Fatalf("result = %q, want the job to start in the background", got)
			}

			report := string(h.Await("sendMessage").Args)
			for _, want := range []string{"finished (exit 0)", "done", tt.wantTurn, "crush-bg-tasks"} {
				if !strings.Contains(report, want) {
					t.Errorf("message %s lacks %q", report, want)
				}
			}
		})
	}
}

// writeSettings writes the global settings file of the agent directory dir; no content writes none.
func writeSettings(t *testing.T, dir, content string) {
	t.Helper()

	if content == "" {
		return
	}

	err := os.MkdirAll(filepath.Join(dir, "pig-crush"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(settings.GlobalPath(dir), []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}
