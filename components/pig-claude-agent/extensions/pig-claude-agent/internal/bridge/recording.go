package bridge

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/digest"
)

// Port of pi-claude-bridge src/session-sync.ts and the recording half of src/session-transcript.ts: the content
// coverage shared by imports and live queries.

// Recording is, per pi message of a Claude Code session, its digest, the uuid of the record that covers it ("" when
// none does) and whether the session can be cut right after it.
type Recording struct {
	Digests  []string
	UUIDs    []string
	Cuttable []bool
}

// ErrInvalidRecording is a recording that breaks the slot invariants; persisted state rejects only this.
var ErrInvalidRecording = errors.New("invalid session recording")

// Validate checks the slot invariants.
func (r Recording) Validate() error {
	if r.Digests == nil || r.UUIDs == nil || r.Cuttable == nil || len(r.Digests) != len(r.UUIDs) || len(r.Digests) != len(
		r.Cuttable,
	) {
		return fmt.Errorf("%w: arrays must be present and aligned", ErrInvalidRecording)
	}

	for i := range r.Digests {
		if r.UUIDs[i] == "" && r.Cuttable[i] {
			return fmt.Errorf("%w: slot %d", ErrInvalidRecording, i)
		}
	}

	return nil
}

func emptyRecording() Recording {
	return Recording{Digests: []string{}, UUIDs: []string{}, Cuttable: []bool{}}
}

// Copy returns a detached copy; a zero Recording copies as an empty one.
func (r Recording) Copy() Recording {
	if r.Digests == nil && r.UUIDs == nil && r.Cuttable == nil {
		return emptyRecording()
	}

	return Recording{
		Digests: append([]string{}, r.Digests...), UUIDs: append([]string{}, r.UUIDs...),
		Cuttable: append([]bool{}, r.Cuttable...),
	}
}

// Prefix is the first count slots.
func (r Recording) Prefix(count int) Recording {
	return Recording{
		Digests: append([]string{}, r.Digests[:count]...), UUIDs: append([]string{}, r.UUIDs[:count]...),
		Cuttable: append([]bool{}, r.Cuttable[:count]...),
	}
}

func (r Recording) append(sum, uuid string, cuttable bool) Recording {
	return Recording{
		Digests: append(r.Digests, sum), UUIDs: append(r.UUIDs, uuid), Cuttable: append(r.Cuttable, cuttable),
	}
}

// Comparison is how pi's history relates to a recording.
type Comparison struct {
	CommonPrefix, CutCount int
	Equal                  bool
}

// CompareHistory finds the common prefix of priors and the recording, and the last cut at or before it.
func CompareHistory(priors []string, recorded Recording) Comparison {
	c := Comparison{}
	for c.CommonPrefix < len(priors) && c.CommonPrefix < len(
		recorded.Digests,
	) && priors[c.CommonPrefix] == recorded.Digests[c.CommonPrefix] {
		c.CommonPrefix++
	}

	c.CutCount = c.CommonPrefix
	for c.CutCount > 0 && !recorded.Cuttable[c.CutCount-1] {
		c.CutCount--
	}

	c.Equal = c.CommonPrefix == len(priors) && c.CommonPrefix == len(recorded.Digests)

	return c
}

// ResolveRecordingCut resolves the cut after the first count slots of recorded in the transcript.
func ResolveRecordingCut(records []ccsession.Record, recorded Recording, count int) (ccsession.Cut, error) {
	err := recorded.Validate()
	if err != nil {
		return ccsession.Cut{}, err
	}

	if count == 0 || count > len(recorded.Digests) || !recorded.Cuttable[count-1] {
		return ccsession.Cut{}, fmt.Errorf("%w %d", errSessionCut, count)
	}

	index, err := lastAnchorIndex(records, recorded.UUIDs[:count])
	if err != nil {
		return ccsession.Cut{}, err
	}

	cut, err := ccsession.ResolveCut(records, records[index].UUID)
	if err != nil {
		return ccsession.Cut{}, fmt.Errorf("resolve session cut: %w", err)
	}
	// A later anchor absent from the file (a torn final append) cannot be inside the cut.
	for _, uuid := range recorded.UUIDs[count:] {
		if uuid == "" {
			continue
		}

		if i := ccsession.FindBoundary(records, uuid); i >= 0 && i <= cut.Index {
			return ccsession.Cut{}, fmt.Errorf("%w at %s", errCutLaterContent, uuid)
		}
	}

	return cut, nil
}

// lastAnchorIndex is the position in records of the latest anchor among uuids ("" marks a slot with none).
func lastAnchorIndex(records []ccsession.Record, uuids []string) (int, error) {
	index := -1

	for _, uuid := range uuids {
		if uuid == "" {
			continue
		}

		i := ccsession.FindBoundary(records, uuid)
		if i < 0 {
			return 0, fmt.Errorf("session boundary %s is %w", uuid, errBoundaryAbsent)
		}

		index = max(index, i)
	}

	if index < 0 {
		return 0, errNullBoundary
	}

	return index, nil
}

// RecordedToolResults is the block Claude Code recorded for each tool result pi still holds unchanged (its digest is in
// recordedDigests), by pi tool call id.
func RecordedToolResults(
	records []ccsession.Record, recordedDigests []string, messages []map[string]any,
) (map[string]json.RawMessage, error) {
	byID := ccsession.ToolResultBlocks(records)

	unchanged := map[string]bool{}
	for _, d := range recordedDigests {
		unchanged[d] = true
	}

	ids := map[string]string{}
	results := map[string]json.RawMessage{}

	for _, m := range messages {
		if m["role"] != kindToolResult {
			continue
		}

		d, err := digest.Message(m)
		if err != nil {
			return nil, err
		}

		if !unchanged[d] {
			continue
		}

		piID := str(m["toolCallId"])

		id, ok := ids[piID]
		if !ok {
			id = convert.SanitizeToolID(piID)
			ids[piID] = id
		}

		if block, ok := byID[id]; ok {
			results[piID] = block
		}
	}

	return results, nil
}
