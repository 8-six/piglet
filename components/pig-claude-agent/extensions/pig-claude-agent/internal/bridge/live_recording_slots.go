package bridge

import (
	"fmt"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/digest"
)

// Results registers the tool results pi delivered, at their pi positions.
func (l *LiveRecording) Results(messages []map[string]any) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	for i := len(l.recorded.Digests); i < len(messages); i++ {
		m := messages[i]
		if m["role"] != kindToolResult {
			continue
		}

		if _, ok := l.slots[i]; ok {
			continue
		}

		d, err := digest.Message(m)
		if err != nil {
			return err
		}

		id := str(m["toolCallId"])
		l.slots[i] = &liveSlot{digest: d, uuid: l.resultUUIDs[id], resultID: id}
	}

	if len(messages) > l.nextIndex {
		l.nextIndex = len(messages)
	}

	l.flush()

	return nil
}

// Result names the record CC wrote for tool call id.
func (l *LiveRecording) Result(id, uuid string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.resultUUIDs[id] = uuid
	for _, s := range l.slots {
		if s.resultID == id {
			s.uuid = uuid
		}
	}

	l.flush()
}

// flush moves the contiguous acknowledged slots into the recording. The caller holds l.mu.
func (l *LiveRecording) flush() {
	for !l.duplicated {
		i := len(l.recorded.Digests)

		s, ok := l.slots[i]
		if !ok || s.uuid == "" {
			return
		}

		l.appendSlotLocked(i, s)
		delete(l.slots, i)
	}
}

// appendSlotLocked adds the acknowledged slot s, the next of the recording at index i. The caller holds l.mu.
func (l *LiveRecording) appendSlotLocked(i int, s *liveSlot) {
	if s.resetTools {
		clear(l.outstanding)
	}

	for _, id := range s.toolCalls {
		l.outstanding[id] = struct{}{}
	}

	if s.resultID != "" {
		delete(l.outstanding, s.resultID)
	}
	// Each live slot stores its own anchor.
	if i > 0 && l.hasPrevious && l.previousUUID == s.uuid {
		l.recorded.Cuttable[i-1] = false
	}

	cuttable := len(l.outstanding) == 0 && !s.nonCuttable
	l.recorded = l.recorded.append(s.digest, s.uuid, cuttable)

	l.previousUUID, l.hasPrevious = s.uuid, true
	if s.assistant {
		l.progress++
	}
}

// bindUserLocked binds the user message at index i to receipt. The caller holds l.mu.
func (l *LiveRecording) bindUserLocked(receipt *steerReceipt, message map[string]any, i int) error {
	receipt.first = min(receipt.first, i)

	d, err := digest.Message(message)
	if err != nil {
		return fmt.Errorf("digest user message %d: %w", i, err)
	}

	existing := l.slots[i]

	switch {
	case i < len(l.recorded.Digests) || (existing != nil && (existing.digest != d || existing.uuid != "")):
		receipt.overlaps = true
	case existing != nil:
		receipt.bound = append(receipt.bound, steerBinding{i, existing})
	default:
		slot := &liveSlot{digest: d}
		l.slots[i] = slot
		receipt.bound = append(receipt.bound, steerBinding{i, slot})
	}

	return nil
}

// duplicate marks the cuts from first on unsafe: CC consumed a second copy of pi content. The caller holds l.mu.
func (l *LiveRecording) duplicate(first int) {
	l.duplicated = true
	for i := first; i < len(l.recorded.Cuttable); i++ {
		l.recorded.Cuttable[i] = false
	}
}

// acknowledgeLocked records a receipt CC took into a turn. The caller holds l.mu.
func (l *LiveRecording) acknowledgeLocked(uuid string) bool {
	receipt, ok := l.steers[uuid]
	if !ok {
		return false
	}

	delete(l.steers, uuid)

	if receipt.overlaps {
		l.duplicate(receipt.first)
	}

	for _, b := range receipt.bound {
		if l.slots[b.index] != b.slot || b.slot.uuid != "" {
			l.duplicate(receipt.first)

			continue
		}

		b.slot.uuid = uuid
		b.slot.nonCuttable = receipt.unsafe
	}

	l.flush()

	return true
}
