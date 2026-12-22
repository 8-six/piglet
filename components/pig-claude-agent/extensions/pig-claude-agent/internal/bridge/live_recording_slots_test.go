package bridge

import "testing"

func TestLiveRecording_ResultsCloseTheOpenToolCall(t *testing.T) {
	l := live(t)
	l.Assistant("sum", []string{"t1"}, "ua", true)

	result := map[string]any{"role": "toolResult", "toolCallId": "t1", "content": "ok"}

	err := l.Results([]map[string]any{{"role": "assistant"}, result})
	if err != nil {
		t.Fatal(err)
	}

	l.Result("t1", "ur")

	got := l.Recorded()
	if len(got.UUIDs) != 2 || got.UUIDs[1] != "ur" || got.Cuttable[0] || !got.Cuttable[1] {
		t.Errorf("recorded = %+v", got)
	}
}

func TestLiveRecording_ASteerRecordedTwiceIsADuplicate(t *testing.T) {
	l := live(t)
	messages := []map[string]any{user("hi")}

	err := l.Users(messages, 0, "first", true, false)
	if err != nil {
		t.Fatal(err)
	}

	err = l.Users(messages, 0, "second", true, true)
	if err != nil {
		t.Fatal(err)
	}

	div, err := l.Divergence(messages)
	if err != nil || !div.Duplicate || !l.HasGaps() || l.Recorded().Cuttable[0] {
		t.Errorf("div = %+v, %v, %+v", div, err, l.Recorded())
	}
}

func TestLiveRecording_ASteerAfterAssistantOutputBlocksTheCut(t *testing.T) {
	l := live(t)

	err := l.Users([]map[string]any{user("hi")}, 0, "s", false, true)
	if err != nil {
		t.Fatal(err)
	}

	l.AssistantObserved()
	l.Acknowledge("s")

	if got := l.Recorded(); len(got.Cuttable) != 1 || got.Cuttable[0] {
		t.Errorf("recorded = %+v", got)
	}
}
