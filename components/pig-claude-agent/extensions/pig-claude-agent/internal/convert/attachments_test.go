package convert

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
)

func TestFormatProjectContext_KeepsOrder(t *testing.T) {
	_, ok := FormatProjectContext(nil)
	if ok {
		t.Error("no files still rendered")
	}

	got, ok := FormatProjectContext([]map[string]any{{"path": "/a", "content": "A"}, {"path": "/b", "content": "B"}})
	if !ok || strings.Index(got, `path="/a"`) > strings.Index(got, `path="/b"`) {
		t.Errorf("context = %q", got)
	}
}

func TestCarriedAttachments_FollowTheirPrompt(t *testing.T) {
	records := []ccsession.RawRecord{
		ccsession.RawRecord(`{"type":"user","uuid":"u1","message":{"content":"first"}}`),
		ccsession.RawRecord(`{"type":"user","uuid":"r1","message":{"content":[{"type":"tool_result"}]}}`),
		ccsession.RawRecord(`{"type":"user","uuid":"u2","message":{"content":"second @f"}}`),
		ccsession.RawRecord(`{"type":"attachment","uuid":"x","parentUuid":"u2","attachment":{"type":"other"}}`),
		ccsession.RawRecord(`{"type":"attachment","uuid":"y","parentUuid":"x",` +
			`"attachment":{"type":"file","filename":"f"}}`),
		ccsession.RawRecord(`{"type":"attachment","uuid":"z","parentUuid":"gone","attachment":{"type":"file"}}`),
		ccsession.RawRecord(`not json`),
	}

	carried := CollectCarriedAttachments(records)
	if len(carried) != 1 || carried[0].UserOrdinal != 1 || carried[0].Text != "second @f" {
		t.Fatalf("carried = %+v", carried)
	}

	msgs := []ccsession.Message{
		{Role: "user", Content: "first"}, {Role: "assistant", Content: "ok"}, {Role: "user", Content: "second @f"},
	}

	placed, skipped := PlaceCarriedAttachments(carried, msgs)
	if len(skipped) != 0 || len(placed) != 1 || placed[0].AfterIndex != 2 {
		t.Errorf("placed = %+v, skipped %v", placed, skipped)
	}

	msgs[2].Content = "edited"

	_, changed := PlaceCarriedAttachments(carried, msgs)
	_, gone := PlaceCarriedAttachments(carried, msgs[:1])

	for _, got := range [][]string{changed, gone} {
		if len(got) != 1 || !strings.HasPrefix(got[0], "f: ") {
			t.Errorf("skipped = %v", got)
		}
	}
}
