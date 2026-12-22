package bridge

import (
	"fmt"
	"sync"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/digest"
)

// --- live recording ---

type liveSlot struct {
	digest      string
	uuid        string
	toolCalls   []string
	resultID    string
	assistant   bool
	nonCuttable bool
	resetTools  bool
}

type steerBinding struct {
	index int
	slot  *liveSlot
}

type steerReceipt struct {
	first    int
	bound    []steerBinding
	overlaps bool
	unsafe   bool
	steering bool
}

// LiveRecording extends a recording as a live query acknowledges pi content.
type LiveRecording struct {
	mu       sync.Mutex
	recorded Recording
	slots    map[int]*liveSlot
	steers   map[string]*steerReceipt
	progress int
	// duplicated: CC consumed a second copy of pi content, so its file holds a record no pi slot represents.
	duplicated   bool
	resultUUIDs  map[string]string
	outstanding  map[string]struct{}
	nextIndex    int
	previousUUID string
	hasPrevious  bool
}

// NewLiveRecording starts from recorded (nil for an empty one) over messages, the pi history it covers, whose pending
// tool calls carry into the live part.
func NewLiveRecording(recorded *Recording, messages []map[string]any) (*LiveRecording, error) {
	l := &LiveRecording{
		slots: map[int]*liveSlot{}, steers: map[string]*steerReceipt{}, resultUUIDs: map[string]string{},
		outstanding: map[string]struct{}{},
	}
	if recorded == nil {
		l.recorded = emptyRecording()
	} else {
		err := recorded.Validate()
		if err != nil {
			return nil, err
		}

		l.recorded = recorded.Copy()
	}

	l.nextIndex = len(l.recorded.Digests)
	for i := 0; i < l.nextIndex && i < len(messages); i++ {
		updatePendingTools(l.outstanding, messages[i])
	}

	return l, nil
}

// Recorded is a copy of the acknowledged prefix.
func (l *LiveRecording) Recorded() Recording {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.recorded.Copy()
}

// HasProgress reports whether a complete assistant step was recorded.
func (l *LiveRecording) HasProgress() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.progress > 0
}

// HasGaps reports pi content Claude Code holds that no recorded slot represents.
func (l *LiveRecording) HasGaps() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.duplicated || l.nextIndex > len(l.recorded.Digests)
}

// Gap records an unrecordable live message (an emitted assistant with no SDK id).
func (l *LiveRecording) Gap() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.nextIndex++
}

// AssistantObserved marks every pending steer unsafe to cut at: a later-turn steer follows output pi merges into its
// next assistant, and cutting at that steer would keep the unrepresented earlier output twice.
func (l *LiveRecording) AssistantObserved() {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, s := range l.steers {
		if s.steering {
			s.unsafe = true
		}
	}
}

// Divergence is where pi's live history first leaves this recording: Index when Diverged, Duplicate when CC holds a
// record no pi slot represents, neither while the history still continues it. Live equality includes pending slots.
type Divergence struct {
	Diverged  bool
	Index     int
	Duplicate bool
}

// Divergence compares messages, pi's live history, with the recording.
func (l *LiveRecording) Divergence(messages []map[string]any) (Divergence, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.duplicated {
		return Divergence{Duplicate: true}, nil
	}

	for i := range l.nextIndex {
		d := ""
		if i < len(l.recorded.Digests) {
			d = l.recorded.Digests[i]
		} else if s, ok := l.slots[i]; ok {
			d = s.digest
		}

		if d == "" || i >= len(messages) {
			return Divergence{Diverged: true, Index: i}, nil
		}

		message := messages[i] //nolint:gosec // G602: the length is checked above

		got, err := digest.Message(message)
		if err != nil {
			return Divergence{}, fmt.Errorf("digest live message %d: %w", i, err)
		}

		if got != d {
			return Divergence{Diverged: true, Index: i}, nil
		}
	}

	return Divergence{}, nil
}

// Users binds a receipt (the prompt or a steer written under uuid) to the exact user slots it delivered from start on.
func (l *LiveRecording) Users( //nolint:revive // reference shape
	messages []map[string]any, start int, uuid string, acknowledged bool, steering bool,
) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	receipt := &steerReceipt{first: len(messages), steering: steering}
	for i := start; i < len(messages); i++ {
		if messages[i]["role"] != kindUser {
			continue
		}

		err := l.bindUserLocked(receipt, messages[i], i)
		if err != nil {
			return err
		}
	}

	if len(messages) > l.nextIndex {
		l.nextIndex = len(messages)
	}

	l.steers[uuid] = receipt
	if acknowledged {
		l.acknowledgeLocked(uuid)
	} else {
		l.flush()
	}

	return nil
}

// Acknowledge records a receipt CC took into a turn.
func (l *LiveRecording) Acknowledge(uuid string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.acknowledgeLocked(uuid)
}

// Assistant takes the next slot for an emitted assistant step; uuid may be "" until CompleteAssistant names it.
func (l *LiveRecording) Assistant(sum string, toolCalls []string, uuid string, resetTools bool) int {
	l.mu.Lock()
	defer l.mu.Unlock()

	index := l.nextIndex
	l.nextIndex++
	l.slots[index] = &liveSlot{
		digest: sum, uuid: uuid, toolCalls: append([]string{}, toolCalls...), assistant: true, resetTools: resetTools,
	}
	l.flush()

	return index
}

// CompleteAssistant names the record covering the assistant slot at index.
func (l *LiveRecording) CompleteAssistant(index int, uuid string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if s, ok := l.slots[index]; ok {
		s.uuid = uuid
	}

	l.flush()
}
