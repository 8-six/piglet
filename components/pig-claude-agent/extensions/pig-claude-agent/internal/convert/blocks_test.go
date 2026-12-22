package convert

import "testing"

func text(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

func image() map[string]any {
	return map[string]any{"type": "image", "data": "aGk=", "mimeType": "image/png"}
}

func TestSanitizeToolID_CountsAstralRunesTwice(t *testing.T) {
	for in, want := range map[string]string{"a_B-9": "a_B-9", "a.b|c": "a_b_c", "é😀": "___"} {
		if got := SanitizeToolID(in); got != want {
			t.Errorf("SanitizeToolID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMapPiToolNameToSdk_Names(t *testing.T) {
	custom := map[string]string{"read": "Read", "Odd": "Kept"}

	for in, want := range map[string]string{
		"": "", "read": "Read", "READ": "Read", "Odd": "Kept", "bash": MCPToolPrefix + "bash",
	} {
		got, err := MapPiToolNameToSdk(in, custom)
		if err != nil || got != want {
			t.Errorf("MapPiToolNameToSdk(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	_, err := MapPiToolNameToSdk(MCPToolPrefix+"read", nil)
	if err == nil {
		t.Error("an SDK name was mapped again")
	}
}

func TestMessageContentToText_MarksUnknownBlocks(t *testing.T) {
	tests := []struct {
		content any
		want    string
	}{
		{"plain", "plain"},
		{nil, ""},
		{[]any{text("a"), image(), text("b")}, "a\nb"},
		{[]any{text("a"), map[string]any{"type": "chart"}}, "a\n[chart]"},
		{[]map[string]any{{"type": "chart"}}, ""},
	}
	for _, tt := range tests {
		if got := MessageContentToText(tt.content); got != tt.want {
			t.Errorf("MessageContentToText(%v) = %q, want %q", tt.content, got, tt.want)
		}
	}
}

func TestNonEmptyToolResultContent_Placeholders(t *testing.T) {
	for _, tt := range []struct {
		msg  map[string]any
		want string
	}{
		{map[string]any{"content": " ", "isError": true}, "Command failed with no output"},
		{map[string]any{"content": []any{}, "toolName": "bash"}, "(" + MCPToolPrefix + "bash completed with no output)"},
		{map[string]any{"content": "ok"}, "ok"},
	} {
		got, err := nonEmptyToolResultContent(tt.msg, nil)
		if err != nil || got != tt.want {
			t.Errorf("content(%v) = %v, %v; want %q", tt.msg, got, err, tt.want)
		}
	}
}
