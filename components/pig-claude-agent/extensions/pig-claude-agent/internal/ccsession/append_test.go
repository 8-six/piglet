package ccsession

import (
	"encoding/json"
	"strings"
	"testing"
)

func heads(t *testing.T, records []json.RawMessage) []map[string]any {
	t.Helper()

	out := make([]map[string]any, len(records))
	for i, r := range records {
		err := json.Unmarshal(r, &out[i])
		if err != nil {
			t.Fatal(err)
		}
	}

	return out
}

func fill(t *testing.T, s *Session) {
	t.Helper()

	for _, err := range []error{
		s.AddUserMessage("<run> & go"),
		s.AddAssistantMessage([]Block{ToolUseBlock{Type: "tool_use", ID: "t1", Name: "x", Input: map[string]any{}}}, ""),
		s.AddToolResultBlocks([]Block{RawBlock(`{"tool_use_id":"t1","type":"tool_result","content":"ok"}`)}),
		s.AddAttachment(map[string]any{"type": "file"}),
		s.AddAssistantMessage([]Block{TextBlock{Type: "text", Text: "done"}}, ""),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSessionSave_WritesAChainAndAppends(t *testing.T) {
	s, _, _ := newSession(t)
	fill(t, s)

	err := s.Save()
	if err != nil {
		t.Fatal(err)
	}

	err = s.AddUserMessage("more")
	if err != nil {
		t.Fatal(err)
	}

	err = s.Save()
	if err != nil {
		t.Fatal(err)
	}

	if warnings := VerifyWrittenSession(s.Path(), s.ID(), 6); warnings != nil {
		t.Fatal(warnings)
	}

	records := heads(t, s.Records())
	for i := 1; i < len(records); i++ {
		if records[i]["parentUuid"] != records[i-1]["uuid"] {
			t.Errorf("record %d breaks the chain", i)
		}
	}

	if records[0]["parentUuid"] != nil || records[5]["uuid"] != s.LastUUID() {
		t.Errorf("chain ends = %v, %v", records[0]["parentUuid"], records[5]["uuid"])
	}
}

func TestSessionAdd_WritesTheCLIWireShape(t *testing.T) {
	s, _, _ := newSession(t)
	fill(t, s)

	raw := string(s.Records()[0])
	if !strings.Contains(raw, "<run> & go") || strings.Index(raw, `"type"`) > strings.Index(raw, `"uuid"`) {
		t.Errorf("record = %s", raw)
	}

	if !strings.Contains(string(s.Records()[2]), `{"tool_use_id":"t1","type":"tool_result"`) {
		t.Errorf("raw block was reordered: %s", s.Records()[2])
	}

	records := heads(t, s.Records())
	for i, want := range map[int]string{1: "tool_use", 4: "end_turn"} {
		message, _ := records[i]["message"].(map[string]any)
		if message["stop_reason"] != want {
			t.Errorf("record %d stop_reason = %v", i, message["stop_reason"])
		}
	}
}

func TestSessionAdd_RejectsEmptyAndWrongBlocks(t *testing.T) {
	s, _, _ := newSession(t)

	for name, err := range map[string]error{
		"empty user":      s.AddUserMessage([]Block{}),
		"empty assistant": s.AddAssistantMessage(nil, ""),
		"no results":      s.AddToolResultBlocks(nil),
		"text as result":  s.AddToolResultBlocks([]Block{TextBlock{Type: "text"}}),
		"foreign session": s.appendRaw(RawRecord(`{"sessionId":"other","parentUuid":null}`)),
		"dangling parent": s.appendRaw(RawRecord(`{"sessionId":"` + s.ID() + `","parentUuid":"gone"}`)),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	if len(s.Records()) != 0 {
		t.Errorf("records = %d", len(s.Records()))
	}
}
