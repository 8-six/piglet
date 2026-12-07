package bridge

import (
	"reflect"
	"strings"
	"testing"
)

func user(content any) map[string]any { return map[string]any{"role": "user", "content": content} }

func TestExtractUserPromptJoinsTheTrailingUserTurn(t *testing.T) {
	messages := []map[string]any{
		user("old question"),
		{"role": "assistant", "content": []any{}},
		user("first"),
		user([]any{map[string]any{"type": "text", "text": "second"}}),
		user(""),
	}

	got, ok := extractUserPrompt(messages)
	if !ok || got != "first\nsecond" {
		t.Errorf("prompt = %q, %t", got, ok)
	}
}

func TestExtractUserPromptNeedsAUserMessageLast(t *testing.T) {
	if _, ok := extractUserPrompt([]map[string]any{user("hi"), {"role": "assistant", "content": []any{}}}); ok {
		t.Error("a history ending with the assistant gave a prompt")
	}

	if got, ok := extractUserPrompt([]map[string]any{user("")}); !ok || got != "" {
		t.Errorf("an empty turn = %q, %t; want an empty prompt that trips the caller's guard", got, ok)
	}
}

func TestExtractUserPromptBlocksOnlyWhenTheTurnHasAnImage(t *testing.T) {
	b := New(Deps{})
	image := map[string]any{"type": "image", "data": "AAAA", "mimeType": "image/png"}

	got, err := b.extractUserPromptBlocks(
		[]map[string]any{user([]any{map[string]any{"type": "text", "text": "look"}, image})},
	)
	if err != nil {
		t.Fatal(err)
	}

	want := []any{
		map[string]any{"type": "text", "text": "look"},
		map[string]any{
			"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": "AAAA"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("blocks = %v, want %v", got, want)
	}

	if got, err := b.extractUserPromptBlocks([]map[string]any{user("plain text")}); got != nil || err != nil {
		t.Errorf("a text-only turn = %v, %v; want nil so the caller sends text", got, err)
	}
}

func TestExtractUserPromptBlocksSkipsAnImageWithoutDataAndNamesBadContent(t *testing.T) {
	b := New(Deps{})

	got, err := b.extractUserPromptBlocks(
		[]map[string]any{user([]any{map[string]any{"type": "image", "mimeType": "image/png"}})},
	)
	if got != nil || err != nil {
		t.Errorf("an image without data = %v, %v", got, err)
	}

	_, err = b.extractUserPromptBlocks([]map[string]any{user(42)})
	if err == nil || !strings.Contains(err.Error(), "got int") {
		t.Errorf("error = %v, want one naming the shape", err)
	}
}

func TestSteerBlocksKeepImagesAndFallBackToText(t *testing.T) {
	b := New(Deps{})

	got, err := b.steerBlocks([]map[string]any{user("go left")})
	if err != nil || !reflect.DeepEqual(got, []any{map[string]any{"type": "text", "text": "go left"}}) {
		t.Errorf("text steer = %v, %v", got, err)
	}

	if got, err := b.steerBlocks([]map[string]any{{"role": "assistant", "content": []any{}}}); got != nil || err != nil {
		t.Errorf("no trailing user turn = %v, %v", got, err)
	}

	image := map[string]any{"type": "image", "data": "AAAA", "mimeType": "image/png"}
	if got, _ := b.steerBlocks([]map[string]any{user([]any{image})}); len(got) != 1 {
		t.Errorf("an image steer = %v", got)
	}
}
