package bridge

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/digest"
)

func digestsOf(t *testing.T, messages ...map[string]any) []string {
	t.Helper()

	d, err := digest.Messages(messages)
	if err != nil {
		t.Fatal(err)
	}

	return d
}

func live(t *testing.T) *LiveRecording {
	t.Helper()

	l, err := NewLiveRecording(nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	return l
}

func TestNewLiveRecording_RejectsABrokenRecording(t *testing.T) {
	_, err := NewLiveRecording(&Recording{}, nil)
	if err == nil {
		t.Error("an unaligned recording was accepted")
	}
}

func TestLiveRecording_AppendsInOrderOnceAcknowledged(t *testing.T) {
	l := live(t)

	err := l.Users([]map[string]any{user("hi")}, 0, "p", false, false)
	if err != nil {
		t.Fatal(err)
	}

	index := l.Assistant("sum", []string{"t1"}, "", true)

	if got := l.Recorded(); len(got.Digests) != 0 || l.HasProgress() || !l.HasGaps() {
		t.Fatalf("recorded before the uuids arrived: %+v", got)
	}

	l.CompleteAssistant(index, "ua")

	if !l.Acknowledge("p") || l.Acknowledge("p") {
		t.Error("the prompt was not acknowledged once")
	}

	got := l.Recorded()
	if len(got.Digests) != 2 || got.UUIDs[0] != "p" || !got.Cuttable[0] || got.Cuttable[1] {
		t.Errorf("recorded = %+v (the open tool call must block a cut)", got)
	}

	assertComplete(t, l)
}

func assertComplete(t *testing.T, l *LiveRecording) {
	t.Helper()

	if !l.HasProgress() || l.HasGaps() {
		t.Error("progress or gaps are wrong")
	}
}

func TestLiveRecording_Divergence(t *testing.T) {
	l := live(t)
	messages := []map[string]any{user("hi")}

	err := l.Users(messages, 0, "p", true, false)
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		messages []map[string]any
		want     Divergence
	}{
		{messages, Divergence{}},
		{[]map[string]any{user("edited")}, Divergence{Diverged: true}},
		{nil, Divergence{Diverged: true}},
	} {
		got, divErr := l.Divergence(tt.messages)
		if divErr != nil || got != tt.want {
			t.Errorf("Divergence(%v) = %+v, %v", tt.messages, got, divErr)
		}
	}

	l.Gap()

	got, err := l.Divergence(messages)
	if err != nil || !got.Diverged || got.Index != 1 {
		t.Errorf("after a gap = %+v, %v", got, err)
	}
}
