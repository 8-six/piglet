package ccsession

import (
	"os"
	"strings"
	"testing"
)

func decode(t *testing.T, lines ...string) []Record {
	t.Helper()

	out := make([]Record, len(lines))
	for i, l := range lines {
		r, err := decodeRecord([]byte(l))
		if err != nil {
			t.Fatal(err)
		}

		out[i] = r
	}

	return out
}

func TestResolveCut_ExtendsOverTrailingChainRecords(t *testing.T) {
	records := decode(
		t,
		`{"type":"user","uuid":"u1","parentUuid":null}`,
		`{"type":"assistant","uuid":"a1","parentUuid":"u1"}`,
		`{"type":"system","uuid":"s1","parentUuid":"a1"}`,
		`{"type":"user","uuid":"side","parentUuid":"u1"}`,
		`{"type":"user","uuid":"u2","parentUuid":"s1"}`,
	)

	cut, err := ResolveCut(records, "a1")
	if err != nil || cut != (Cut{UUID: "s1", Index: 2}) {
		t.Errorf("cut = %+v, %v", cut, err)
	}

	_, err = ResolveCut(records, "side")
	if err == nil || !strings.Contains(err.Error(), "primary parent chain") {
		t.Errorf("a side branch cut = %v", err)
	}

	_, err = ResolveCut(decode(
		t,
		`{"type":"user","uuid":"a","parentUuid":"b"}`,
		`{"type":"user","uuid":"b","parentUuid":"a"}`,
	), "a")
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("cycle = %v", err)
	}
}

func TestToolResultBlocks_IndexesUserResultsVerbatim(t *testing.T) {
	got := ToolResultBlocks(decode(
		t,
		`{"type":"user","message":{"content":[{"tool_use_id":"a","type":"tool_result"},{"type":"text"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_result","tool_use_id":"b"}]}}`,
	))

	if len(got) != 1 || string(got["a"]) != `{"tool_use_id":"a","type":"tool_result"}` {
		t.Errorf("blocks = %v", got)
	}
}

func TestSavePrefixSession_RestampsAndLinks(t *testing.T) {
	s, _, _ := newSession(t)

	err := s.AddUserMessage("new")
	if err != nil {
		t.Fatal(err)
	}

	prefix := decode(t, `{"type":"user","uuid":"old","parentUuid":null,"sessionId":"before"}`)

	n, err := SavePrefixSession(s, prefix, "old")
	if err != nil || n != 2 {
		t.Fatalf("saved %d, %v", n, err)
	}

	if warnings := VerifyWrittenSession(s.Path(), s.ID(), 2); warnings != nil {
		t.Fatal(warnings)
	}

	data, _ := os.ReadFile(s.Path())
	if !strings.Contains(string(data), `"parentUuid":"old"`) {
		t.Errorf("file = %s", data)
	}

	_, err = SavePrefixSession(s, prefix, "old")
	if err == nil {
		t.Error("an existing session file was overwritten")
	}
}

func TestWithField_KeepsKeyOrder(t *testing.T) {
	for in, want := range map[string]string{
		`{"a":"x","sessionId":"old","b":1}`: `{"a":"x","sessionId":"new","b":1}`,
		`{"a":1}`:                           `{"a":1,"sessionId":"new"}`,
		`{}`:                                `{"sessionId":"new"}`,
	} {
		got, err := withField([]byte(in), "sessionId", "new")
		if err != nil || string(got) != want {
			t.Errorf("withField(%s) = %s, %v", in, got, err)
		}
	}
}

func TestVerifyWrittenSession_Warns(t *testing.T) {
	path := t.TempDir() + "/s.jsonl"

	if got := VerifyWrittenSession(path, "s", 1); len(got) != 1 || !strings.HasPrefix(got[0], "file missing") {
		t.Errorf("missing = %v", got)
	}

	for body, want := range map[string]string{
		`{"sessionId":"s"}` + "\n" + `{"sessionId":"s"}`: "record count mismatch",
		`null`:              "malformed JSONL",
		`{"sessionId":"t"}`: "sessionId drift",
	} {
		err := os.WriteFile(path, []byte(body), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		if got := VerifyWrittenSession(path, "s", 1); len(got) != 1 || !strings.HasPrefix(got[0], want) {
			t.Errorf("%q = %v, want %q", body, got, want)
		}
	}
}
