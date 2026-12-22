package ccproto

import (
	"slices"
	"strings"
	"testing"
)

func TestBuildArgs_OrderMatchesTheSDK(t *testing.T) {
	bare, dashed := "v", "-x"
	got := BuildArgs(Options{
		ThinkingDisabled: true, Effort: "high", MaxTurns: 1, Model: "m", DebugFile: "d", Resume: "r",
		ForkSession: true, ResumeSessionAt: "at", SessionID: "s", AllowedTools: []string{"a", "b"},
		DisallowedTools: []string{"c"}, ToolsSet: true, SettingSourcesSet: true, SettingSources: []string{"user"},
		StrictMcpConfig: true, PermissionMode: "p", IncludePartialMessages: true, NoSessionPersistence: true,
		ExtraArgs: []ExtraArg{{Key: "flag"}, {Key: "k", Value: &bare}, {Key: "n", Value: &dashed}},
		Settings:  map[string]any{"b": true, "a": "<x>"},
	})
	want := strings.Fields(`--output-format stream-json --verbose --input-format stream-json --thinking=disabled
		--effort=high --max-turns=1 --model=m --debug-file=d --resume=r --fork-session --resume-session-at=at
		--session-id=s --allowedTools=a,b --disallowedTools=c --tools= --setting-sources=user --strict-mcp-config
		--permission-mode=p --include-partial-messages --no-session-persistence --flag --k v --n=-x
		--settings {"a":"<x>","b":true}`)

	if !slices.Equal(got, want) {
		t.Errorf("args =\n%q\nwant\n%q", got, want)
	}

	if len(BuildArgs(Options{})) != 5 {
		t.Errorf("empty options = %q", BuildArgs(Options{}))
	}
}
