package bridge

import (
	"maps"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/digest"
)

// stepBlockLocked converts a completed SDK block to the block pi was given, ok false for kinds it never sees.
func (q *QueryContext) stepBlockLocked(block map[string]any) (converted map[string]any, ok bool) {
	switch block[keyType] {
	case kindText:
		text := str(block[kindText])

		return map[string]any{keyType: kindText, kindText: text}, text != ""
	case kindThinking:
		return map[string]any{
			keyType: kindThinking, kindThinking: block[kindThinking], keyThinkingSignature: block["signature"],
		}, true
	case kindToolUse:
		name, named := piToolNameFor(str(block[keyName]), q.customToolNameToPi)
		if !named {
			return nil, false
		}

		return map[string]any{
			keyType: kindToolCall, "id": block["id"], keyName: name, keyArguments: mapToolArgs(name, obj(block[keyInput])),
		}, true
	default:
		return nil, false
	}
}

// assistantStepLocked returns the step for an API message id, creating it. The caller holds q.mu.
func (q *QueryContext) assistantStepLocked(id string) *assistantStep {
	step := q.assistantSteps[id]
	if step == nil {
		step = &assistantStep{seen: map[string]bool{}}
		q.assistantSteps[id] = step
	}

	return step
}

// finishedToolArgsLocked is the input Claude Code's completed tool_use carries (the input it runs and records, e.g. "5"
// converted for an integer param), nil when the finished block has not arrived. The caller holds q.mu.
func (q *QueryContext) finishedToolArgsLocked(id string) map[string]any {
	step := q.assistantSteps[q.turnStreamMessageID]
	if step == nil {
		return nil
	}

	for _, raw := range step.content {
		if block := obj(raw); block[keyType] == kindToolCall && str(block["id"]) == id {
			return obj(deepCopy(block[keyArguments]))
		}
	}

	return nil
}

// recordAssistantEmissionLocked snapshots the assistant message pi is given at done.
func (b *Bridge) recordAssistantEmissionLocked(q *QueryContext) {
	out := q.turnOutput
	if out == nil || out["stopReason"] == kindError || out["stopReason"] == stopAborted || q.turnEmissionRecorded {
		return
	}

	q.turnEmissionRecorded = true

	id := q.turnStreamMessageID
	if id == "" {
		id = q.lastAssistantMessageID
	}

	if id == "" {
		q.recording.Gap()
		b.debugf("recording gap: emitted assistant has no completed SDK message id")

		return
	}

	step := q.assistantStepLocked(id)
	if step.emitted == nil && !b.emitStepLocked(q, step, out, id) {
		return
	}

	b.completeAssistantRecordingLocked(q, step)
}

// emitStepLocked records what pi was given for an API message and links every message the turn was made of to it.
func (b *Bridge) emitStepLocked(q *QueryContext, step *assistantStep, out map[string]any, id string) bool {
	d, err := digest.Message(out)
	if err != nil {
		q.recording.Gap()
		b.debugf("recording gap: emitted assistant cannot be digested: %v", err)

		return false
	}

	content := q.blocksLocked()
	toolCalls := q.toolCallIDsLocked()

	ids := append([]string{}, q.turnAssistantIDs...)
	if len(ids) == 0 {
		ids = []string{id}
	}

	template := map[string]any{}
	maps.Copy(template, out)

	template[keyContent] = []any{}

	step.emitted = &emittedStep{
		digest: d, index: q.recording.Assistant(d, toolCalls, "", len(content) > 0), template: template, ids: ids,
	}
	for _, apiID := range ids {
		if part := q.assistantSteps[apiID]; part != nil {
			part.emitted = step.emitted
		}
	}

	return true
}

// completeAssistantRecordingLocked names the record covering an emitted step once every API message it was made of has
// echoed and their blocks add up to what pi was given. The caller holds q.mu.
func (b *Bridge) completeAssistantRecordingLocked(q *QueryContext, step *assistantStep) {
	e := step.emitted
	if e == nil {
		return
	}

	var content []any

	lastUUID := ""

	for i, apiID := range e.ids {
		part := q.assistantSteps[apiID]
		if part == nil || part.uuid == "" {
			b.debugf(
				"recording gap: emitted assistant is not fully covered by completed SDK messages (%s)", strings.Join(e.ids, ","),
			)

			return
		}

		content = append(content, part.content...)
		if i == len(e.ids)-1 {
			lastUUID = part.uuid
		}
	}

	whole := map[string]any{}
	maps.Copy(whole, e.template)

	if content == nil {
		content = []any{}
	}

	whole[keyContent] = content

	d, err := digest.Message(whole)
	if err != nil || d != e.digest {
		b.debugf(
			"recording gap: emitted assistant is not fully covered by completed SDK messages (%s)", strings.Join(e.ids, ","),
		)

		return
	}

	q.recording.CompleteAssistant(e.index, lastUUID)
}
