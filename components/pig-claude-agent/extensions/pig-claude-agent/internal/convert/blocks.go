package convert

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
)

var unsafeToolIDChars = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

// SanitizeToolID replaces every character the API rejects in a tool id with "_".
func SanitizeToolID(id string) string {
	return unsafeToolIDChars.ReplaceAllStringFunc(id, func(c string) string {
		if []rune(c)[0] > maxBMPRune {
			return "__"
		}

		return "_"
	})
}

// MapPiToolNameToSdk names a pi tool as a rebuilt transcript has to call it.
func MapPiToolNameToSdk(name string, custom map[string]string) (string, error) {
	if name == "" {
		return "", nil
	}

	normalized := strings.ToLower(name)
	if strings.HasPrefix(normalized, MCPToolPrefix) {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return "", fmt.Errorf("mapPiToolNameToSdk: %q is already an SDK tool name — pi history holds pi tool names", name)
	}

	if sdk, ok := custom[name]; ok {
		return sdk, nil
	}

	if sdk, ok := custom[normalized]; ok {
		return sdk, nil
	}

	return MCPToolPrefix + name, nil
}

// flatBlock is the part of a content block the text helpers read, whether it arrived as decoded JSON or as a ccsession
// block.
type flatBlock struct{ Type, Text, Data, MimeType string }

func str(v any) string {
	s, _ := v.(string)

	return s
}

//nolint:cyclop // port of the reference; its control flow stays comparable
func flatBlocks(content any) ([]flatBlock, bool) {
	var out []flatBlock

	fromMap := func(m map[string]any) {
		typ := "undefined"
		if s, ok := m[fieldType].(string); ok {
			typ = s
		}

		out = append(out, flatBlock{typ, str(m[blockText]), str(m["data"]), str(m["mimeType"])})
	}

	switch c := content.(type) {
	case []any:
		out = []flatBlock{}

		for _, b := range c {
			if m, ok := b.(map[string]any); ok {
				fromMap(m)
			}
		}
	case []map[string]any:
		out = []flatBlock{}

		for _, m := range c {
			fromMap(m)
		}
	case []ccsession.Block:
		// Only converted user messages arrive as ccsession blocks (PlaceCarriedAttachments), and those hold text, image
		// and tool_result blocks.
		out = []flatBlock{}

		for _, b := range c {
			switch b := b.(type) {
			case ccsession.TextBlock:
				out = append(out, flatBlock{Type: blockText, Text: b.Text})
			case ccsession.ImageBlock:
				out = append(out, flatBlock{Type: blockImage, Data: b.Source.Data, MimeType: b.Source.MediaType})
			case ccsession.ToolResultBlock:
				out = append(out, flatBlock{Type: blockToolResult})
			default:
			}
		}
	default:
		return nil, false
	}

	return out, true
}

// MessageContentToText flattens a message's content to text.
func MessageContentToText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}

	blocks, _ := flatBlocks(content)

	var parts []string

	hasText := false

	for _, b := range blocks {
		if b.Type == blockText && b.Text != "" {
			parts = append(parts, b.Text)
			hasText = true
		} else if b.Type != blockText && b.Type != blockImage {
			parts = append(parts, "["+b.Type+"]")
		}
	}

	if !hasText {
		return ""
	}

	return strings.Join(parts, "\n")
}

func base64Image(mimeType, data string) ccsession.ImageBlock {
	return ccsession.ImageBlock{
		Type: blockImage, Source: ccsession.ImageSource{Type: "base64", MediaType: mimeType, Data: data},
	}
}

// toolResultContent flattens a tool result to text, which is how Claude Code stores most of them.
func toolResultContent(content any) any { //nolint:cyclop // port of the reference
	blocks, isArray := flatBlocks(content)

	hasImage := false
	for _, b := range blocks {
		hasImage = hasImage || (b.Type == blockImage && b.Data != "" && b.MimeType != "")
	}

	if !isArray || !hasImage {
		return MessageContentToText(content)
	}

	out := []ccsession.Block{}

	for _, b := range blocks {
		switch {
		case b.Type == blockText && b.Text != "":
			out = append(out, ccsession.TextBlock{Type: blockText, Text: b.Text})
		case b.Type == blockImage && b.Data != "" && b.MimeType != "":
			out = append(out, base64Image(b.MimeType, b.Data))
		case b.Type != blockText && b.Type != blockImage:
			// Same marker MessageContentToText leaves, so the text and image paths
			// describe an extension's output the same way.
			out = append(out, ccsession.TextBlock{Type: blockText, Text: "[" + b.Type + "]"})
		default:
		}
	}

	return out
}

// nonEmptyToolResultContent is the result's content, or the placeholder Claude Code itself substitutes live for an
// empty one (the API rejects an empty result marked is_error).
func nonEmptyToolResultContent(msg map[string]any, custom map[string]string) (any, error) {
	content := toolResultContent(msg["content"])
	if text, ok := content.(string); !ok || strings.TrimSpace(text) != "" {
		return content, nil
	}

	if isError, _ := msg["isError"].(bool); isError {
		return "Command failed with no output", nil
	}

	name, err := MapPiToolNameToSdk(str(msg["toolName"]), custom)
	if err != nil {
		return nil, err
	}

	return "(" + name + " completed with no output)", nil
}
