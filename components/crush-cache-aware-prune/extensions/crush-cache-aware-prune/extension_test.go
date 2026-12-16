//nolint:goconst // test fixtures repeat literal keys and model names
package crushcacheawareprune

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

//nolint:cyclop // checks every field of the tool definition
func TestCompressToolDescriptionAndSchema(t *testing.T) {
	state := engine.NewState()
	def := compressTool(state)

	if def.Name != engine.CompressTool || def.Label != "Compress" || def.Description == "" || def.PromptSnippet == "" {
		t.Fatalf("definition = %+v", def)
	}

	for _, want := range []string{"crush_compress", "summary", "queue", "protected", "Paths", "line numbers"} {
		if !strings.Contains(strings.ToLower(def.Description), strings.ToLower(want)) {
			t.Errorf("description missing %q", want)
		}
	}

	guidelines := strings.Join(def.PromptGuidelines, "\n")
	if !strings.Contains(guidelines, engine.CompressTool) || !strings.Contains(guidelines, "edit") {
		t.Errorf("guidelines = %q", guidelines)
	}

	props, _ := def.Parameters["properties"].(map[string]any)
	for _, key := range []string{"tool_call_ids", "summary"} {
		field, _ := props[key].(map[string]any)
		if field == nil || field["description"] == "" || field["type"] == "" {
			t.Errorf("parameter %s = %v", key, field)
		}
	}

	required, _ := def.Parameters["required"].([]any)
	if len(required) != 2 {
		t.Errorf("required = %v", required)
	}
}

func TestCompressMessage(t *testing.T) {
	applied := compressMessage(engine.CompressResult{Applied: 2})
	if !strings.Contains(applied, "Compressed the output of 2 tool call(s)") {
		t.Fatalf("applied = %q", applied)
	}

	warm := compressMessage(engine.CompressResult{Applied: 1, Warm: true})
	if !strings.Contains(warm, "warm cache") {
		t.Fatalf("warm = %q", warm)
	}

	queued := compressMessage(engine.CompressResult{
		Queued: 2, Ignored: []engine.Ignored{{ID: "x", Reason: "protected tool or path"}},
	})
	if !strings.Contains(queued, "Queued compression of 2") || !strings.Contains(queued, "x (protected tool or path)") {
		t.Fatalf("queued = %q", queued)
	}

	if got := compressMessage(engine.CompressResult{}); got != "Nothing was compressed." {
		t.Fatalf("empty = %q", got)
	}
}

//nolint:cyclop // checks every report field
func TestReportOfIncludesNewFields(t *testing.T) {
	figures := engine.Figures{
		Enabled: true, Paused: false, Requests: 3, ProfileName: "anthropic (Claude, 5m)", Read: 0.1, Write: 1.25,
		TTL: 5 * time.Minute, TTLObserved: true, Known: true, CacheState: "warm", LastResponseAt: 123,
		Results: map[string]int{"hand": 1}, LastRequest: 100, Tokens: 200, ByKind: map[string]int{"hand": 200},
		FreeBatches: 1, WarmBatches: 1, RebuildCost: 25, NetSavings: 175,
		PendingResults: 1, PendingTokens: 50, QueuedCompress: 2, QueuedTokens: 80,
		Apply: true, Warm: true, Reason: "ok",
		DecisionHorizon: 10, DecisionRemoved: 100, DecisionTail: 200, DecisionMargin: 2,
		DecisionSaving: 50, DecisionRebuild: 40, DecisionPaid: 20,
		CapEnabled: true, CapActive: true, MaxTokens: 250_000, Window: 400_000, Used: 200_000, Percent: 80,
		Compacting: true, Compactions: 1, PreExpiries: 2, CompressEnabled: true, CompressResults: 1,
		NudgeCount: 1, LastNudgeTokens: 150_000, LastNudgeAt: 456,
		SettingsErrors: []string{"bad key"}, SettingsUnknownKeys: []string{"bad"},
	}

	report := reportOf(figures, []engine.Pruned{{ID: "a", Tool: "read", Target: "x", Kind: "hand", Turn: 1, Tokens: 10}})

	if report.Profile.Read != 0.1 || report.Profile.Write != 1.25 || !report.Profile.TTLObserved ||
		report.Applied.RebuildCost != 25 || report.Applied.NetSavings != 175 {
		t.Fatalf("report profile/applied = %+v %+v", report.Profile, report.Applied)
	}

	if !report.Decision.Apply || report.Decision.Horizon != 10 || report.Decision.RebuildCost != 20 ||
		report.Compress.Queued != 2 || report.Compress.QueuedTokens != 80 ||
		report.Nudge.Count != 1 || report.Nudge.LastTokens != 150_000 ||
		len(report.Settings.Errors) != 1 || len(report.Settings.UnknownKeys) != 1 ||
		report.Cap.MaxTokens != 250_000 || report.Cap.PreExpiries != 2 {
		t.Fatalf("report = %+v", report)
	}

	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}

	text := string(data)
	for _, key := range []string{
		`"horizon":10`, `"rebuildCost"`, `"queuedTokens":80`, `"lastTokens":150000`, `"unknownKeys"`,
	} {
		if !strings.Contains(text, key) {
			t.Errorf("report JSON missing %s: %s", key, text)
		}
	}
}

//nolint:gocognit,cyclop // walks completions, description and settings groups
func TestPruneCompletionsAndSettingsPage(t *testing.T) {
	items, err := pruneCompletions("re")
	if err != nil || len(items) != 2 {
		t.Fatalf("completions = %+v, %v", items, err)
	}

	for _, want := range []string{"now", "reload", "set", "restore", "hand", "status", "stats"} {
		if !strings.Contains(pruneDescription, want) {
			t.Errorf("description missing %q", want)
		}
	}

	page := settingsPage("/agent/prune.json")
	if page.ID != "crush-cache-aware-prune" || page.Title != "Pruning" || page.File != "/agent/prune.json" {
		t.Fatalf("page = %+v", page)
	}

	keys := map[string]TabField{}

	for _, group := range page.Groups {
		for _, field := range group.Fields {
			keys[field.Key] = field
			if field.Help == "" || field.Default == nil {
				t.Errorf("field %s incomplete: %+v", field.Key, field)
			}
		}
	}

	if len(keys) != 16 {
		t.Fatalf("page fields = %d, want 16", len(keys))
	}

	if !strings.Contains(keys["protect.tools"].Help, "agent") ||
		!strings.Contains(keys["protect.tools"].Help, engine.CompressTool) {
		t.Errorf("protect tools help = %q", keys["protect.tools"].Help)
	}

	if keys["contextCap.maxTokens"].Default != 0 || !strings.Contains(keys["contextCap.maxTokens"].Help, "reserve") {
		t.Errorf("cap tokens field = %+v", keys["contextCap.maxTokens"])
	}
}

func TestNudgeSendOptionsAreNextTurnWithoutTriggeringATurn(t *testing.T) {
	opts := nudgeSendOptions()
	if opts.DeliverAs != "nextTurn" || opts.TriggerTurn == nil || *opts.TriggerTurn {
		t.Fatalf("nudge send options = %+v, want deliverAs nextTurn and triggerTurn false", opts)
	}
}

func TestSchemaFileIsShipped(t *testing.T) {
	data, err := os.ReadFile("prune.schema.json")
	if err != nil {
		t.Fatal(err)
	}

	var schema map[string]any

	err = json.Unmarshal(data, &schema)
	if err != nil {
		t.Fatalf("schema = %v", err)
	}

	if schema["$schema"] == "" || schema["type"] != "object" {
		t.Fatalf("schema header = %v", schema)
	}

	props, _ := schema["properties"].(map[string]any)
	if len(props) != 6 {
		t.Fatalf("schema top-level properties = %d, want 6", len(props))
	}
}

func TestCardHelpers(t *testing.T) {
	paint := func(_, text string) string { return text }

	rows := cardBody(paint, "summary", "result")
	if len(rows) != 2 || rows[0] != "summary" || rows[1] != "result" {
		t.Fatalf("cardBody = %v", rows)
	}

	if got := cardBody(paint, "", ""); len(got) != 1 || got[0] != "No output" {
		t.Fatalf("empty card = %v", got)
	}

	result := sdk.ToolRenderResult{Content: []map[string]any{
		{"type": "text", "text": "a"}, {"type": "text", "text": "b"},
	}}
	if got := resultText(result); got != "a\nb" {
		t.Fatalf("resultText = %q", got)
	}

	if got := errorRows("x\n"); len(got) != 1 || got[0] != "x" {
		t.Fatalf("errorRows = %v", got)
	}
}

type fakeTimer struct {
	clock   *fakeClock
	delay   time.Duration
	fn      func()
	stopped bool
}

func (t *fakeTimer) Stop() { t.stopped = true }

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

func (c *fakeClock) AfterFunc(delay time.Duration, fn func()) timerHandle {
	c.mu.Lock()
	defer c.mu.Unlock()

	t := &fakeTimer{clock: c, delay: delay, fn: fn}
	c.timers = append(c.timers, t)

	return t
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

// fire runs every timer that is still armed, oldest first, without sleeping.
func (c *fakeClock) fire() int {
	c.mu.Lock()
	pending := c.timers
	c.timers = nil
	c.mu.Unlock()

	ran := 0

	for _, t := range pending {
		if t.stopped {
			continue
		}

		t.stopped = true
		t.fn()

		ran++
	}

	return ran
}

func (c *fakeClock) armed() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	count := 0

	for _, t := range c.timers {
		if !t.stopped {
			count++
		}
	}

	return count
}

//nolint:cyclop // checks the lifecycle, cancellation, idempotent stop and replacement
func TestPreExpiryTimerLifecycleUsesClockWithoutSleeping(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0)}
	timer := newPreExpiryTimer(clock)

	fired := 0

	timer.set(time.Second, func() { fired++ })

	if clock.armed() != 0 || clock.fire() != 0 {
		t.Fatal("timer must not arm before session_start")
	}

	timer.start()
	timer.start()
	timer.set(5*time.Second, func() { fired++ })

	if clock.armed() != 1 || clock.fire() != 1 || fired != 1 {
		t.Fatalf("armed=%d fired=%d", clock.armed(), fired)
	}

	timer.set(time.Second, func() { fired += 10 })
	timer.cancel()

	if clock.fire() != 0 || fired != 1 {
		t.Fatal("cancel must drop the armed timer")
	}

	timer.set(time.Second, func() { fired += 10 })
	timer.stop()
	timer.stop()

	if clock.fire() != 0 || fired != 1 {
		t.Fatal("stop must drop the armed timer and be idempotent")
	}

	timer.set(time.Second, func() { fired += 10 })

	if clock.armed() != 0 {
		t.Fatal("timer must stay inactive after session_shutdown")
	}

	timer.start()

	first := 0

	timer.set(time.Second, func() { first++ })
	timer.set(2*time.Second, func() { first += 100 })

	if clock.fire() != 1 || first != 100 {
		t.Fatalf("replacement fired = %d, want 100", first)
	}
}
