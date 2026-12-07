package bridge

// The recording taps of index.ts (tapRecording, incorporate, recordAssistantEmission, completeAssistantRecording): what
// a live query learns from Claude Code's frames about which pi messages its session file now covers.

import (
	"maps"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/digest"
)

// topLevel reports whether frame has parent_tool_use_id present and null: a frame of the main conversation, not of a
// Claude Code subagent.
func topLevel(frame map[string]any) bool {
	v, present := frame["parent_tool_use_id"]

	return present && v == nil
}

// incorporate records that CC took the input written under uuid into a turn, and drops it from the steers that keep
// stdin open. Stdin still stays open until that turn's result, since its MCP calls need it. It reports whether the uuid
// was pending.
func (b *Bridge) incorporate(q *QueryContext, uuid string) bool {
	recorded := q.recording.Acknowledge(uuid)
	q.mu.Lock()
	removed := q.removePendingSteer(uuid)
	q.mu.Unlock()

	return removed || recorded
}

// tapRecording runs on every frame, before the UI gate: echoes after a tool boundary still belong to the emitted step,
// not to whatever stream is currently attached.
func (b *Bridge) tapRecording(q *QueryContext, frame map[string]any) {
	typ := str(frame[keyType])
	msg := obj(frame[keyMessage])
	synthetic := msg[keyModel] == modelSynthetic

	if observesAssistant(frame, typ, synthetic) {
		q.recording.AssistantObserved()
		b.incorporateTurnOpener(q)
	}

	if typ == kindResult {
		q.mu.Lock()
		q.sawResult = true

		q.turnOpener = ""
		if len(q.pendingSteerUUIDs) > 0 {
			q.turnOpener = q.pendingSteerUUIDs[0]
		}
		q.mu.Unlock()
	}

	if uuid := str(frame["uuid"]); typ == kindUser && topLevel(frame) && uuid != "" {
		b.tapUserFrame(q, frame, msg, uuid)
	}

	if typ != kindAssistant || !topLevel(frame) || synthetic || typed[bool](frame[stopAborted]) {
		return
	}

	b.tapAssistantMessage(q, frame, msg)
}

// observesAssistant reports whether frame is the first sign of assistant output: a top-level, non-synthetic assistant
// message or the start or delta of a content block.
func observesAssistant(frame map[string]any, typ string, synthetic bool) bool {
	if !topLevel(frame) {
		return false
	}

	if typ == kindAssistant {
		return !synthetic
	}

	eventType := str(obj(frame["event"])[keyType])

	return typ == kindStreamEvent && (eventType == "content_block_start" || eventType == "content_block_delta")
}

// incorporateTurnOpener acknowledges the turn's opening input. CC persists it before calling the API but never replays
// one holding its own tags (e.g. <task-notification>), so the turn's first output incorporates it.
func (b *Bridge) incorporateTurnOpener(q *QueryContext) {
	q.mu.Lock()
	opener := q.turnOpener
	q.turnOpener = ""
	q.mu.Unlock()

	if opener != "" && b.incorporate(q, opener) {
		b.debugf("recording: turn opener %s was never replayed; its first output acknowledges it", opener)
	}
}

// tapUserFrame acknowledges a replayed user message and names the record of each tool result it carries.
func (b *Bridge) tapUserFrame(q *QueryContext, frame, msg map[string]any, uuid string) {
	if typed[bool](frame["isReplay"]) {
		b.incorporate(q, uuid)
	}

	for _, raw := range list(msg[keyContent]) {
		if block := obj(raw); block[keyType] == "tool_result" {
			q.recording.Result(str(block["tool_use_id"]), uuid)
		}
	}
}

// tapAssistantMessage folds a completed assistant message's blocks into its step and checks the step's coverage.
func (b *Bridge) tapAssistantMessage(q *QueryContext, frame, msg map[string]any) {
	id := str(msg["id"])

	q.mu.Lock()
	defer q.mu.Unlock()

	step := q.assistantStepLocked(id)

	uuid := str(frame["uuid"])
	if step.seen[uuid] {
		return
	}

	step.seen[uuid] = true
	if step.emitted == nil {
		q.lastAssistantMessageID = id
	}

	for _, raw := range list(msg[keyContent]) {
		if block, ok := q.stepBlockLocked(id, obj(raw)); ok {
			step.content = append(step.content, block)
		}
	}

	step.uuid = uuid
	b.completeAssistantRecordingLocked(q, step)
}

// stepBlockLocked converts a completed SDK block to the block pi was given, ok false for kinds it never sees. The
// caller holds q.mu.
func (q *QueryContext) stepBlockLocked(id string, block map[string]any) (converted map[string]any, ok bool) {
	switch block[keyType] {
	case kindText:
		text := str(block[kindText])

		return map[string]any{keyType: kindText, kindText: text}, text != ""
	case kindThinking:
		return map[string]any{
			keyType: kindThinking, kindThinking: block[kindThinking], keyThinkingSignature: block["signature"],
		}, true
	case kindToolUse:
		name, named := q.piToolNameLocked(id, block)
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

// recordAssistantEmissionLocked snapshots the assistant message pi is given at done. SDK completed blocks can arrive
// before or after; equality proves the whole step is covered. The caller holds q.mu.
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

// emitStepLocked records what pi was given for an API message and links every message the turn was made of to it. It
// reports false, after noting a gap, when the message cannot be digested. The caller holds q.mu.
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
