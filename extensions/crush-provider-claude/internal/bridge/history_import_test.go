package bridge

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccsession"
)

func TestImportHistory(t *testing.T) {
	newSession := func(t *testing.T) *ccsession.Session {
		t.Helper()

		s, err := ccsession.Create(ccsession.Options{ProjectPath: "/work", ClaudeDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}

		return s
	}
	t.Run("every message gets the uuid of the record that covers it; cuts close only at a complete turn", func(
		t *testing.T,
	) {
		s := newSession(t)
		messages := []map[string]any{
			recUser("hi"), recToolCall("X", "Y"), resultMsg("X"), recUser("steer"), resultMsg("Y"), recToolCall(),
		}
		messages[5]["content"] = []any{map[string]any{"type": "text", "text": "done"}}

		rec, err := ImportHistory(s, messages, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}

		records := s.Records()
		if len(records) != 5 { // user, assistant, results, steer, assistant
			t.Fatalf("records = %d", len(records))
		}

		uuidOf := func(i int) string {
			var head struct {
				UUID string `json:"uuid"`
			}

			_ = json.Unmarshal(records[i], &head)

			return head.UUID
		}

		if !reflect.DeepEqual(rec.Digests, digests(t, messages...)) {
			t.Fatal("digests")
		}
		// A slot's anchor is the last write at or before it in file order: the second result, written in the results
		// record before the steer, anchors at the steer.
		wantUUIDs := []string{uuidOf(0), uuidOf(1), uuidOf(2), uuidOf(3), uuidOf(3), uuidOf(4)}
		if !reflect.DeepEqual(rec.UUIDs, wantUUIDs) {
			t.Fatalf("uuids = %v, want %v", rec.UUIDs, wantUUIDs)
		}
		// The results record collects both results, so the steer that pi recorded between them and the first result are
		// not cut points; the batch closes at the last result.
		if !reflect.DeepEqual(rec.Cuttable, []bool{true, false, false, false, true, true}) {
			t.Fatalf("cuttable = %v", rec.Cuttable)
		}
	})

	t.Run("a repair's synthetic result and an aborted assistant leave null, uncuttable slots", func(t *testing.T) {
		s := newSession(t)
		aborted := map[string]any{"role": "assistant", "provider": "claude", "content": []any{}}
		messages := []map[string]any{recUser("hi"), recToolCall("X"), aborted, recUser("again"), recToolCall()}
		messages[4]["content"] = []any{map[string]any{"type": "text", "text": "ok"}}

		rec, err := ImportHistory(s, messages, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}

		if rec.UUIDs[2] != "" || rec.UUIDs[3] == "" {
			t.Fatalf("recording = %+v", rec)
		}
		// The call stays pending until an assistant with content closes the turn, so nothing between the call and that
		// assistant is a cut point.
		if !reflect.DeepEqual(rec.Cuttable, []bool{true, false, false, false, true}) {
			t.Fatalf("recording = %+v", rec)
		}
	})

	t.Run("a recorded tool result block is written verbatim", func(t *testing.T) {
		s := newSession(t)
		messages := []map[string]any{recToolCall("X"), resultMsg("X")}

		raw := json.RawMessage(`{"tool_use_id":"X","type":"tool_result","content":"[saved to a file]"}`)

		_, err := ImportHistory(s, messages, nil, nil, map[string]json.RawMessage{"X": raw})
		if err != nil {
			t.Fatal(err)
		}

		if got := string(s.Records()[1]); !strings.Contains(got, string(raw)) {
			t.Fatalf("record = %s", got)
		}
	})
}
