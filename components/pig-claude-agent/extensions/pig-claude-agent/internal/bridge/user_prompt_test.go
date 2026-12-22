package bridge

import (
	"errors"
	"testing"
)

func TestExtractUserPrompt_JoinsTheTrailingTurn(t *testing.T) {
	messages := []map[string]any{user("old"), {"role": "assistant"}, user("a"), user(""), user("b")}

	if got := extractUserPrompt(messages); got != "a\nb" {
		t.Errorf("prompt = %q", got)
	}

	if extractUserPrompt(messages[:2]) != "" {
		t.Error("an assistant tail gave a prompt")
	}
}

func TestBridge_PromptBlocksOnlyWithImages(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	image := map[string]any{"type": "image", "data": "x", "mimeType": "image/png"}

	got, err := b.extractUserPromptBlocks([]map[string]any{user("a")})
	if got != nil || err != nil {
		t.Errorf("text only = %v, %v", got, err)
	}

	got, err = b.extractUserPromptBlocks([]map[string]any{
		user("a"), {"role": "user", "content": []any{image, map[string]any{"type": "image"}}},
	})
	if err != nil || len(got) != 2 || obj(obj(got[1])["source"])["media_type"] != "image/png" {
		t.Errorf("blocks = %v, %v", got, err)
	}

	_, err = b.extractUserPromptBlocks([]map[string]any{{"role": "user", "content": 1}})
	if !errors.Is(err, errPromptContent) {
		t.Errorf("bad content = %v", err)
	}

	steer, err := b.steerBlocks([]map[string]any{user("s")})
	if err != nil || len(steer) != 1 {
		t.Errorf("steer = %v, %v", steer, err)
	}
}
