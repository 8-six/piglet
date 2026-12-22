// Package digest hashes a pi conversation message's conversion-visible content, ignoring metadata (pi-claude-bridge
// src/message-digests.ts).
package digest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

type part struct{ typ, text, data, mimeType string }

func parts(content any) ([]part, bool) {
	var raw []any

	switch c := content.(type) {
	case []any:
		raw = c
	case []map[string]any:
		for _, m := range c {
			raw = append(raw, m)
		}
	default:
		return nil, false
	}

	out := make([]part, 0, len(raw))
	for _, r := range raw {
		m, _ := r.(map[string]any)
		out = append(out, part{
			typ: str(m["type"]), text: str(m[blockText]), data: str(m["data"]), mimeType: str(m["mimeType"]),
		})
	}

	return out, true
}

func str(v any) string {
	s, _ := v.(string)

	return s
}

//nolint:cyclop,gocognit // port of the reference; its control flow stays comparable
func writeUser(h hash.Hash, m map[string]any) {
	if s, ok := m["content"].(string); ok {
		_, _ = h.Write([]byte("user:string:"))

		if s == "" {
			s = "[empty]"
		}

		writeString(h, s)

		return
	}

	content, isArray := parts(m["content"])
	if !isArray {
		_, _ = h.Write([]byte("user:fallback:"))
		writeString(h, "[empty]")

		return
	}

	hasParts := false
	for _, b := range content {
		hasParts = hasParts || (b.typ == blockText && b.text != "") ||
			(b.typ == blockImage && b.data != "" && b.mimeType != "")
	}

	if !hasParts {
		_, _ = h.Write([]byte("user:fallback:"))
		writeString(h, "[image]")

		return
	}

	_, _ = h.Write([]byte("user:blocks["))

	for _, b := range content {
		if b.typ == blockText && b.text != "" {
			_, _ = h.Write([]byte("text:"))
			writeString(h, b.text)
		} else if b.typ == blockImage && b.data != "" && b.mimeType != "" {
			_, _ = h.Write([]byte("image:"))
			writeString(h, b.mimeType)
			writeString(h, b.data)
		}
	}

	_, _ = h.Write([]byte("]user"))
}

//nolint:cyclop // port of the reference; its control flow stays comparable
func writeToolResult(h hash.Hash, m map[string]any) {
	_, _ = h.Write([]byte("toolResult:"))
	writeString(h, str(m["toolCallId"]))

	if isError, _ := m["isError"].(bool); isError {
		_, _ = h.Write([]byte("b1"))
	} else {
		_, _ = h.Write([]byte("b0"))
	}

	content, _ := parts(m["content"])

	hasImage := false
	for _, b := range content {
		hasImage = hasImage || (b.typ == blockImage && b.data != "" && b.mimeType != "")
	}

	if !hasImage {
		_, _ = h.Write([]byte("tool-content:text:"))
		writeString(h, convert.MessageContentToText(m["content"]))

		return
	}

	_, _ = h.Write([]byte("tool-content:blocks["))

	for _, b := range content {
		switch {
		case b.typ == blockText && b.text != "":
			_, _ = h.Write([]byte("text:"))
			writeString(h, b.text)
		case b.typ == blockImage && b.data != "" && b.mimeType != "":
			_, _ = h.Write([]byte("image:"))
			writeString(h, b.mimeType)
			writeString(h, b.data)
		case b.typ != blockText && b.typ != blockImage:
			_, _ = h.Write([]byte("text:"))
			writeString(h, "["+b.typ+"]")
		default:
		}
	}

	_, _ = h.Write([]byte("]tool-content"))
}

func replayableThinking(m, block map[string]any) bool {
	return str(block["type"]) == "thinking" && m["provider"] == convert.ProviderID && str(block["thinkingSignature"]) != ""
}

//nolint:cyclop,funlen,gocognit // port of the reference; its control flow stays comparable
func writeAssistant(h hash.Hash, m map[string]any) error {
	var content []map[string]any

	switch c := m["content"].(type) {
	case []any:
		for _, r := range c {
			b, _ := r.(map[string]any)
			content = append(content, b)
		}
	case []map[string]any:
		content = c
	default:
	}

	if len(content) == 0 {
		_, _ = h.Write([]byte("assistant:omitted"))

		return nil
	}

	converted := false
	for _, b := range content {
		converted = converted || (str(b["type"]) == blockText && str(b[blockText]) != "") || str(
			b["type"],
		) == "toolCall" || replayableThinking(m, b)
	}

	if !converted {
		_, _ = h.Write([]byte("assistant:placeholder"))

		return nil
	}

	_, _ = h.Write([]byte("assistant:blocks["))

	for _, b := range content {
		switch {
		case str(b["type"]) == blockText && str(b[blockText]) != "":
			_, _ = h.Write([]byte("text:"))
			writeString(h, str(b[blockText]))
		case replayableThinking(m, b):
			_, _ = h.Write([]byte("thinking:"))
			writeString(h, str(b["thinking"]))
			writeString(h, str(b["thinkingSignature"]))
		case str(b["type"]) == "toolCall":
			_, _ = h.Write([]byte("toolCall:"))
			writeString(h, str(b["id"]))
			writeString(h, str(b["name"]))

			args := b["arguments"]
			if args == nil {
				args = map[string]any{}
			}

			err := writeJSON(h, args)
			if err != nil {
				return err
			}
		default:
		}
	}

	_, _ = h.Write([]byte("]assistant"))

	return nil
}

// Message hashes one non-system pi conversation message.
func Message(m map[string]any) (string, error) {
	h := sha256.New()

	switch m["role"] {
	case "user":
		writeUser(h, m)
	case "assistant":
		err := writeAssistant(h, m)
		if err != nil {
			return "", err
		}
	case "toolResult":
		writeToolResult(h, m)
	default:
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return "", fmt.Errorf("digest expects a non-system conversation message, got role %v", m["role"])
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// Messages returns one digest per message.
func Messages(messages []map[string]any) ([]string, error) {
	out := make([]string, len(messages))
	for i, m := range messages {
		d, err := Message(m)
		if err != nil {
			return nil, fmt.Errorf("message %d: %w", i, err)
		}

		out[i] = d
	}

	return out, nil
}

// bytesPerUnit is the size of one UTF-16 unit.
const bytesPerUnit = 2
