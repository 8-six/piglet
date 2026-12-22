package bridge

// The recording taps of index.ts (tapRecording, incorporate, recordAssistantEmission, completeAssistantRecording): what
// a live query learns from Claude Code's frames about which pi messages its session file now covers.

// topLevel reports whether frame has parent_tool_use_id present and null: a frame of the main conversation, not of a
// Claude Code subagent.
func topLevel(frame map[string]any) bool {
	v, present := frame["parent_tool_use_id"]

	return present && v == nil
}

// incorporate records that CC took the input written under uuid into a turn, and drops it from the steers that keep
// stdin open.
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

// incorporateTurnOpener acknowledges the turn's opening input.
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
		if block, ok := q.stepBlockLocked(obj(raw)); ok {
			step.content = append(step.content, block)
		}
	}

	step.uuid = uuid
	b.completeAssistantRecordingLocked(q, step)
}
