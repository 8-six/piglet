package engine

import (
	"encoding/json"
	"maps"
	"math"
	"path"
	"unicode/utf16"
)

const (
	roleUser       = "user"
	roleAssistant  = "assistant"
	roleToolResult = "toolResult"
	roleSystem     = "system"

	keyType = "type"
	keyText = "text"

	charsPerToken = 4 // PiG's estimate
)

// object, list and str read a JSON value of the given shape; any other shape reads as empty.
func object(v any) map[string]any {
	m, _ := v.(map[string]any)

	return m
}

func list(v any) []any {
	l, _ := v.([]any)

	return l
}

func isTrue(v any) bool {
	b, _ := v.(bool)

	return b
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

// call is one tool call and its result.
type call struct {
	ID, Tool string
	Args     map[string]any
	Turn     int // the user turn the call was made in, from 1
	Result   int // index of the result message, -1 while it has none
	IsError  bool
	Tokens   int // estimate of the result's content
	Order    int // position among the conversation's calls
}

// conversation is the indexed message list of one request.
type conversation struct {
	Messages []any
	Calls    []*call // in the order they were made
	ByID     map[string]*call
	Turns    int   // user turns
	Tokens   []int // estimate of every message
}

// total is the token estimate of the whole conversation.
func (c *conversation) total() int {
	total := 0
	for _, n := range c.Tokens {
		total += n
	}

	return total
}

// index reads a context event's message list; messages it does not understand are kept and counted.
func index(messages []any) *conversation {
	c := &conversation{Messages: messages, ByID: map[string]*call{}, Tokens: make([]int, len(messages))}

	for i, raw := range messages {
		m := object(raw)
		c.Tokens[i] = estimate(m)

		switch valueAsString(m["role"]) {
		case roleUser:
			c.Turns++
		case roleAssistant:
			c.addCalls(m)
		case roleToolResult:
			id := valueAsString(m["toolCallId"])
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

func valueAsString(v any) string {
	s, _ := v.(string)

	return s
}

func (c *conversation) addCalls(m map[string]any) {
	for _, b := range list(m["content"]) {
		block := object(b)
		if valueAsString(block[keyType]) != "toolCall" {
			continue
		}

		id, name := valueAsString(block["id"]), valueAsString(block["name"])

		if id == "" {
			continue
		}

		added := &call{
			ID: id, Tool: name, Args: arguments(block["arguments"]), Turn: max(c.Turns, 1), Result: -1,
			Order: len(c.Calls),
		}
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
				chars += utf16Len(valueAsString(block[key]))
			}

			if block[keyType] == "toolCall" {
				data, _ := json.Marshal(block["arguments"]) //nolint:errchkjson // arguments came from JSON
				chars += utf16Len(valueAsString(block["name"])) + len(data)
			}
		}
	default:
	}

	chars += utf16Len(valueAsString(m["summary"]))

	return int(math.Ceil(float64(chars) / charsPerToken))
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// estimateText is the token estimate of a plain text payload.
func estimateText(s string) int { return estimate(map[string]any{"content": s}) }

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

func placeholder(r reason) string {
	return "[Output pruned to save context: " + string(r) + ". Run the tool again if you need it.]"
}

// saving is what replacing a result of tokens with text removes.
func saving(tokens int, text string) int {
	return max(0, tokens-estimateText(text))
}

// callInfo is one call captured from the last request for compression, hand pruning and nudges.
type callInfo struct {
	ID, Tool, Target string
	Turn, Tokens     int
	Result, Order    int
	IsError          bool
}

// snapshot indexes the last request's calls and token counts for tools called between requests.
type snapshot struct {
	Messages int
	Total    int
	Tokens   []int
	Calls    []callInfo
	ByID     map[string]callInfo
}

func snapshotOf(c *conversation) *snapshot {
	s := &snapshot{
		Messages: len(c.Messages), Total: c.total(), Tokens: append([]int(nil), c.Tokens...),
		Calls: make([]callInfo, 0, len(c.Calls)), ByID: make(map[string]callInfo, len(c.Calls)),
	}

	for _, x := range c.Calls {
		info := callInfo{
			ID: x.ID, Tool: x.Tool, Target: x.path(), Turn: x.Turn, Tokens: x.Tokens, Result: x.Result,
			Order: x.Order, IsError: x.IsError,
		}
		s.Calls = append(s.Calls, info)
		s.ByID[x.ID] = info
	}

	return s
}

// cleanPath is a comparable path for superseded reads.
func cleanPath(p string) string {
	if p == "" {
		return ""
	}

	return path.Clean(p)
}
