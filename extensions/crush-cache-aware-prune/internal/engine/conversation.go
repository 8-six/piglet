package engine

import (
	"encoding/json"
	"maps"
	"math"
	"unicode/utf16"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

const (
	roleUser       = "user"
	roleAssistant  = "assistant"
	roleToolResult = "toolResult"

	keyType = "type"
	keyText = "text"

	charsPerToken = 4 // PiG's estimate
	defaultRead   = 0.1
)

// object, list and str read a JSON value of the given shape; any other shape reads as empty.
func object(v any) map[string]any {
	m, _ := v.(map[string]any) //nolint:revive // any other shape reads as empty

	return m
}

func list(v any) []any {
	l, _ := v.([]any) //nolint:revive // any other shape reads as empty

	return l
}

func isTrue(v any) bool {
	b, _ := v.(bool) //nolint:revive // any other shape is false

	return b
}

// call is one tool call and its result.
type call struct {
	ID, Tool string
	Args     map[string]any
	Turn     int // the user turn the call was made in, from 1
	Result   int // index of the result message, -1 while it has none
	IsError  bool
	Tokens   int // estimate of the result's content
}

// conversation is the indexed message list of one request.
type conversation struct {
	Messages []any
	Calls    []*call // in the order they were made
	ByID     map[string]*call
	Turns    int   // user turns
	Tokens   []int // estimate of every message
}

// index reads a context event's message list; messages it does not understand are kept and counted.
func index(messages []any) *conversation {
	c := &conversation{Messages: messages, ByID: map[string]*call{}, Tokens: make([]int, len(messages))}

	for i, raw := range messages {
		m := object(raw)
		c.Tokens[i] = estimate(m)

		switch value.As[string](m["role"]) {
		case roleUser:
			c.Turns++
		case roleAssistant:
			c.addCalls(m)
		case roleToolResult:
			id := value.As[string](m["toolCallId"])
			if found := c.ByID[id]; found != nil {
				found.Result = i
				found.IsError = isTrue(m["isError"])
				found.Tokens = c.Tokens[i]
			}
		default:
		}
	}

	return c
}

func (c *conversation) addCalls(m map[string]any) {
	for _, b := range list(m["content"]) {
		block := object(b)
		if value.As[string](block[keyType]) != "toolCall" {
			continue
		}

		id, name := value.As[string](block["id"]), value.As[string](block["name"])

		if id == "" {
			continue
		}

		added := &call{ID: id, Tool: name, Args: arguments(block["arguments"]), Turn: max(c.Turns, 1), Result: -1}
		c.Calls = append(c.Calls, added)
		c.ByID[id] = added
	}
}

// arguments reads tool call arguments, which arrive as an object or as a JSON string.
func arguments(v any) map[string]any {
	switch a := v.(type) {
	case map[string]any:
		return a
	case string:
		var m map[string]any
		if json.Unmarshal([]byte(a), &m) == nil {
			return m
		}
	default:
	}

	return map[string]any{}
}

// estimate is PiG's own: UTF-16 characters over the text a message carries, divided by four, rounded up.
func estimate(m map[string]any) int {
	chars := 0

	switch content := m["content"].(type) {
	case string:
		chars = utf16Len(content)
	case []any:
		for _, b := range content {
			block := object(b)

			for _, key := range []string{keyText, "thinking"} {
				chars += utf16Len(value.As[string](block[key]))
			}

			if block[keyType] == "toolCall" {
				data, _ := json.Marshal(block["arguments"]) //nolint:errchkjson // arguments came from JSON
				chars += utf16Len(value.As[string](block["name"])) + len(data)
			}
		}
	default:
	}

	chars += utf16Len(value.As[string](m["summary"]))

	return int(math.Ceil(float64(chars) / charsPerToken))
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// path is the file a call reads or writes.
func (c *call) path() string {
	for _, key := range []string{"path", "file_path", "filePath", "file"} {
		if s, ok := c.Args[key].(string); ok && s != "" {
			return s
		}
	}

	return ""
}

// wholeFile reports whether a read has no offset or limit.
func (c *call) wholeFile() bool {
	for _, key := range []string{"offset", "limit", "start_line", "end_line", "startLine", "endLine"} {
		if _, ok := c.Args[key]; ok {
			return false
		}
	}

	return true
}

// key is the tool and arguments in canonical form; equal keys are identical calls.
func (c *call) key() string {
	data, _ := json.Marshal(c.Args) //nolint:errchkjson // arguments came from JSON; map keys marshal sorted

	return c.Tool + "\x00" + string(data)
}

// replace copies messages with the results at the given indexes carrying text; the others stay the same objects, so PiG
// sees them unchanged.
func replace(messages []any, results map[int]string) []any {
	out := make([]any, len(messages))
	copy(out, messages)

	for i, text := range results {
		m := object(messages[i])
		if m == nil {
			continue
		}

		changed := make(map[string]any, len(m))
		maps.Copy(changed, m)

		changed["content"] = []any{map[string]any{keyType: keyText, keyText: text}}
		out[i] = changed
	}

	return out
}
