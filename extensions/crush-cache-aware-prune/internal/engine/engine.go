// Package engine implements cache-aware pruning independently of the SDK.
package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

// CapStart is a context cap compaction to run.
type CapStart struct {
	Tokens, Limit int
}

// BeginCap decides the context cap: when a run leaves tokens above the cap on a model whose window is larger and no cap
// compaction runs, it marks one as running and returns it.
func (s *State) BeginCap(tokens *int, window int, allowed func() bool) (CapStart, bool) {
	cfg := s.cfg.get()
	if !cfg.ContextCap.Enabled || tokens == nil {
		return CapStart{}, false
	}

	limit := cfg.ContextCap.MaxTokens
	if window <= limit || *tokens <= limit || !allowed() {
		return CapStart{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.capping {
		return CapStart{}, false
	}

	s.capping = true
	s.compactions++

	return CapStart{Tokens: *tokens, Limit: limit}, true
}

// EndCap marks the cap compaction as finished.
func (s *State) EndCap() {
	s.mu.Lock()
	s.capping = false
	s.mu.Unlock()
}

// CompactionAllowed reads PiG's settings: compaction must be on, and the model must have no compaction.modelOverrides
// entry (the user tuned those).
func CompactionAllowed(all map[string]any, provider, model string) bool {
	compaction := object(all["compaction"])
	if enabled, ok := compaction["enabled"].(bool); ok && !enabled {
		return false
	}

	_, tuned := object(compaction["modelOverrides"])[provider+"/"+model]

	return !tuned
}

const pruneOff = "off"

// Completion describes an argument offered for /prune.
type Completion struct {
	Value       string
	Description string
}

// Completions returns the subcommands matching the unfinished argument.
func Completions(prefix string) []Completion {
	if strings.ContainsAny(prefix, " \t\n\r") {
		return nil
	}

	options := []Completion{{"now", "Prune on the next request"}, {"on", "Enable pruning"}, {pruneOff, "Pause pruning"}}

	prefix = strings.ToLower(prefix)

	var out []Completion

	for _, option := range options {
		if option.Value != prefix && strings.HasPrefix(option.Value, prefix) {
			out = append(out, option)
		}
	}

	return out
}

// ErrCompressArgs reports missing compression IDs or summary.
var ErrCompressArgs = errors.New("tool_call_ids and summary are required")

// Compress records the replacement of the named tool outputs by the model's summary; the next request applies it.
func (s *State) Compress(params map[string]any) (Entry, int, error) {
	summary := strings.TrimSpace(value.As[string](params["summary"]))

	var ids []string

	for _, v := range list(params["tool_call_ids"]) {
		if id := value.As[string](v); id != "" {
			ids = append(ids, id)
		}
	}

	if len(ids) == 0 || summary == "" {
		return Entry{}, 0, ErrCompressArgs
	}

	calls := map[string]string{ids[0]: "[Compressed by the model. Summary of this and later outputs:]\n" + summary}
	kinds := map[string]string{ids[0]: kindCompress}

	for _, id := range ids[1:] {
		calls[id] = fmt.Sprintf("[Compressed by the model; see the summary in the output of %s.]", ids[0])
		kinds[id] = kindCompress
	}

	return s.ledger.apply(calls, kinds), len(ids), nil
}

const (
	roleUser       = "user"
	roleAssistant  = "assistant"
	roleToolResult = "toolResult"

	keyType = "type"
	keyText = "text"

	charsPerToken = 4 // PiG's estimate
	defaultRead   = 0.1
)

// object, list and str read a JSON value of the given shape; any other shape reads as empty.
func object(v any) map[string]any {
	m, _ := v.(map[string]any)

	return m
}

func list(v any) []any {
	l, _ := v.([]any)

	return l
}

func isTrue(v any) bool {
	b, _ := v.(bool)

	return b
}

// call is one tool call and its result.
type call struct {
	ID, Tool string
	Args     map[string]any
	Turn     int // the user turn the call was made in, from 1
	Result   int // index of the result message, -1 while it has none
	IsError  bool
	Tokens   int // estimate of the result's content
}

// conversation is the indexed message list of one request.
type conversation struct {
	Messages []any
	Calls    []*call // in the order they were made
	ByID     map[string]*call
	Turns    int   // user turns
	Tokens   []int // estimate of every message
}

// index reads a context event's message list; messages it does not understand are kept and counted.
func index(messages []any) *conversation {
	c := &conversation{Messages: messages, ByID: map[string]*call{}, Tokens: make([]int, len(messages))}

	for i, raw := range messages {
		m := object(raw)
		c.Tokens[i] = estimate(m)

		switch value.As[string](m["role"]) {
		case roleUser:
			c.Turns++
		case roleAssistant:
			c.addCalls(m)
		case roleToolResult:
			id := value.As[string](m["toolCallId"])
			if found := c.ByID[id]; found != nil {
				found.Result = i
				found.IsError = isTrue(m["isError"])
				found.Tokens = c.Tokens[i]
			}
		default:
		}
	}

	return c
}

func (c *conversation) addCalls(m map[string]any) {
	for _, b := range list(m["content"]) {
		block := object(b)
		if value.As[string](block[keyType]) != "toolCall" {
			continue
		}

		id, name := value.As[string](block["id"]), value.As[string](block["name"])

		if id == "" {
			continue
		}

		added := &call{ID: id, Tool: name, Args: arguments(block["arguments"]), Turn: max(c.Turns, 1), Result: -1}
		c.Calls = append(c.Calls, added)
		c.ByID[id] = added
	}
}

// arguments reads tool call arguments, which arrive as an object or as a JSON string.
func arguments(v any) map[string]any {
	switch a := v.(type) {
	case map[string]any:
		return a
	case string:
		var m map[string]any
		if json.Unmarshal([]byte(a), &m) == nil {
			return m
		}
	default:
	}

	return map[string]any{}
}

// estimate is PiG's own: UTF-16 characters over the text a message carries, divided by four, rounded up.
func estimate(m map[string]any) int {
	chars := 0

	switch content := m["content"].(type) {
	case string:
		chars = utf16Len(content)
	case []any:
		for _, b := range content {
			block := object(b)

			for _, key := range []string{keyText, "thinking"} {
				chars += utf16Len(value.As[string](block[key]))
			}

			if block[keyType] == "toolCall" {
				data, _ := json.Marshal(block["arguments"]) //nolint:errchkjson // arguments came from JSON
				chars += utf16Len(value.As[string](block["name"])) + len(data)
			}
		}
	default:
	}

	chars += utf16Len(value.As[string](m["summary"]))

	return int(math.Ceil(float64(chars) / charsPerToken))
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// path is the file a call reads or writes.
func (c *call) path() string {
	for _, key := range []string{"path", "file_path", "filePath", "file"} {
		if s, ok := c.Args[key].(string); ok && s != "" {
			return s
		}
	}

	return ""
}

// wholeFile reports whether a read has no offset or limit.
func (c *call) wholeFile() bool {
	for _, key := range []string{"offset", "limit", "start_line", "end_line", "startLine", "endLine"} {
		if _, ok := c.Args[key]; ok {
			return false
		}
	}

	return true
}

// key is the tool and arguments in canonical form; equal keys are identical calls.
func (c *call) key() string {
	data, _ := json.Marshal(c.Args) //nolint:errchkjson // arguments came from JSON; map keys marshal sorted

	return c.Tool + "\x00" + string(data)
}

// replace copies messages with the results at the given indexes carrying text; the others stay the same objects, so PiG
// sees them unchanged.
func replace(messages []any, results map[int]string) []any {
	out := make([]any, len(messages))
	copy(out, messages)

	for i, text := range results {
		m := object(messages[i])
		if m == nil {
			continue
		}

		changed := make(map[string]any, len(m))
		maps.Copy(changed, m)

		changed["content"] = []any{map[string]any{keyType: keyText, keyText: text}}
		out[i] = changed
	}

	return out
}

// plan is the outcome of one request.
type plan struct {
	Replace     map[int]string    // result message index to placeholder: applied prunes, and fresh ones when allowed
	Removed     map[string]int    // tokens the placeholders in Replace remove, per kind
	Fresh       map[string]string // new prunes by call ID, applied only when Verdict.Apply
	FreshKinds  map[string]string
	FreshTokens int // what the fresh prunes remove
	Tail        int // what their earliest change makes the cache rewrite
	Verdict     verdict
}

func placeholder(r reason) string {
	return fmt.Sprintf("[Output pruned to save context: %s. Run the tool again if you need it.]", r)
}

// saving is what replacing a result of tokens with text removes.
func saving(tokens int, text string) int {
	return max(0, tokens-estimate(map[string]any{"content": text}))
}

// run decides one request: re-apply the applied prunes, find new ones, ask the gate.
func run(c *conversation, s Settings, l *ledger, p profile, m moment, deciding bool) plan { //nolint:revive
	out := plan{
		Replace: map[int]string{}, Removed: map[string]int{}, Fresh: map[string]string{}, FreshKinds: map[string]string{},
	}
	protected := s.protectedTools()

	for _, x := range c.Calls {
		text, kind, ok := l.get(x.ID)
		if !ok || x.Result < 0 || protected[x.Tool] {
			continue
		}

		out.Replace[x.Result] = text
		out.Removed[kind] += saving(x.Tokens, text)
	}

	if !deciding {
		return out
	}

	first := len(c.Messages)

	for id, r := range find(c, s) {
		if _, _, done := l.get(id); done || l.isRestored(id) {
			continue
		}

		x := c.ByID[id]
		text := placeholder(r)

		out.Fresh[id], out.FreshKinds[id] = text, r.kind()
		out.FreshTokens += saving(x.Tokens, text)
		first = min(first, x.Result)
	}

	for i := first; i < len(c.Tokens); i++ {
		out.Tail += c.Tokens[i]
	}

	out.Verdict = decide(p, m, out.FreshTokens, out.Tail, gateOptions{
		Horizon: s.Gate.Horizon, Margin: s.Gate.Margin, WarmPrunes: s.Gate.WarmPrunes,
	})

	if out.Verdict.Apply {
		for id, text := range out.Fresh {
			x := c.ByID[id]
			out.Replace[x.Result] = text
			out.Removed[out.FreshKinds[id]] += saving(x.Tokens, text)
		}
	}

	return out
}

// moment is what is known about the cache right before a request.
type moment struct {
	Since       time.Duration // since the last response started; 0 when there was none
	Invalidated bool          // the cached prefix is lost anyway: compaction or a model change
	Forced      bool          // /prune now
}

// verdict is the gate's decision and why.
type verdict struct {
	Apply  bool
	Reason string
	Warm   bool // applied while the cache was warm, paying for a rebuild
}

// gateOptions are the gate's settings.
type gateOptions struct {
	Horizon    int
	Margin     float64
	WarmPrunes bool
}

// coldSlack is added to the TTL before the cache counts as cold: the TTL runs from the start of the last request and
// Since is measured from the timestamp of the last message, so this errs towards warm.
const coldSlack = 30 * time.Second

// decide applies a change when it costs no cache rebuild (cold, already invalidated, or forced) or, while warm, when
// the reads it saves over the horizon exceed the rebuild by the margin:
//
//	Horizon x removed x Read  >=  Margin x tail x (Write - Read)
//
// Prices are multiples of the input price, so the rule holds for money and for plan usage alike.
func decide(p profile, m moment, removed, tail int, o gateOptions) verdict {
	switch {
	case removed <= 0:
		return verdict{Reason: "nothing to prune"}
	case m.Forced:
		return verdict{Apply: true, Reason: "forced by /prune now"}
	case m.Invalidated:
		return verdict{Apply: true, Reason: "the cache was invalidated anyway"}
	case m.Since > 0 && m.Since > p.TTL+coldSlack:
		return verdict{
			Apply: true, Reason: fmt.Sprintf("the cache is cold (idle %s, TTL %s)", m.Since.Round(time.Second), p.TTL),
		}
	case !o.WarmPrunes:
		return verdict{Reason: "cache warm; waiting for a free moment"}
	case !p.Known:
		return verdict{Reason: "cache warm and its pricing unknown; waiting for a free moment"}
	}

	saving := float64(o.Horizon) * float64(removed) * p.Read
	cost := o.Margin * float64(tail) * (p.Write - p.Read)

	if saving >= cost {
		return verdict{
			Apply: true, Warm: true, Reason: fmt.Sprintf("saving %.0f >= rebuild %.0f token-equivalents", saving, cost),
		}
	}

	return verdict{Reason: fmt.Sprintf("cache warm; saving %.0f < rebuild %.0f token-equivalents", saving, cost)}
}

// The glyphs this package draws, matching the frontend's style/glyphs.go: an extension cannot import the frontend, so
// it keeps its own copy of the tokens it uses.
const (
	glyphSeparator = "·" // between parts of one line
)

// EntryType and StatsType are the custom session entries the prunes and the statistics are saved as; the latest
// statistics win on restore.
const (
	// EntryType identifies saved pruning batches.
	EntryType = "crush-prune"
	// StatsType identifies cumulative pruning statistics.
	StatsType = "crush-prune:stats"
)

// Entry is one saved batch: the placeholder and the kind per tool call ID, or the calls the user restored, whose
// results go back in full and are never pruned again.
type Entry struct {
	Calls    map[string]string `json:"calls,omitempty"`
	Kinds    map[string]string `json:"kinds,omitempty"`
	Restored []string          `json:"restored,omitempty"`
}

// Stats are cumulative over the session.
type Stats struct {
	Saved       map[string]int `json:"saved"` // token-requests per kind: each request adds what its placeholders removed
	Requests    int            `json:"requests"`
	FreeApplies int            `json:"freeApplies"` // batches applied at a free moment
	WarmApplies int            `json:"warmApplies"` // batches applied while warm
}

func (s Stats) total() int {
	total := 0
	for _, n := range s.Saved {
		total += n
	}

	return total
}

type applied struct{ text, kind string }

// ledger holds the prunes of a session: the applied ones stay applied so the cached prefix never changes back.
type ledger struct {
	mu       sync.Mutex // guards every field
	applied  map[string]applied
	restored map[string]bool // calls the user restored, never pruned again
	stats    Stats
	last     int // tokens removed from the last request
}

func newLedger() *ledger {
	l := &ledger{}
	l.reset()

	return l
}

func (l *ledger) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.applied, l.restored, l.stats, l.last = map[string]applied{}, map[string]bool{}, Stats{Saved: map[string]int{}}, 0
}

// restore replays saved entries in order, then the latest saved statistics.
func (l *ledger) restore(entries []Entry, saved *Stats) {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, e := range entries {
		l.add(e)
	}

	if saved != nil {
		l.stats = *saved
		if l.stats.Saved == nil {
			l.stats.Saved = map[string]int{}
		}
	}
}

func (l *ledger) add(e Entry) {
	for id, text := range e.Calls {
		l.applied[id] = applied{text: text, kind: e.Kinds[id]}
	}

	for _, id := range e.Restored {
		delete(l.applied, id)
		l.restored[id] = true
	}
}

// apply records new prunes and returns the entry to save.
func (l *ledger) apply(calls, kinds map[string]string) Entry {
	l.mu.Lock()
	defer l.mu.Unlock()

	e := Entry{Calls: calls, Kinds: kinds}
	l.add(e)

	return e
}

// unprune restores an applied prune and returns the entry to save; ok is false when id is not pruned.
func (l *ledger) unprune(id string) (e Entry, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if _, ok := l.applied[id]; !ok {
		return Entry{}, false
	}

	e = Entry{Restored: []string{id}}
	l.add(e)

	return e, true
}

// isRestored reports a call the user restored.
func (l *ledger) isRestored(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.restored[id]
}

func (l *ledger) get(id string) (text, kind string, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	a, ok := l.applied[id]

	return a.text, a.kind, ok
}

// counts is the number of applied prunes per kind.
func (l *ledger) counts() map[string]int {
	l.mu.Lock()
	defer l.mu.Unlock()

	out := map[string]int{}
	for _, a := range l.applied {
		out[a.kind]++
	}

	return out
}

// request records one request: the tokens removed per kind, and whether a batch was applied and how.
func (l *ledger) request(removed map[string]int, appliedNow, warm bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.stats.Requests++
	l.last = 0

	for kind, n := range removed {
		l.stats.Saved[kind] += n
		l.last += n
	}

	switch {
	case appliedNow && warm:
		l.stats.WarmApplies++
	case appliedNow:
		l.stats.FreeApplies++
	default:
	}
}

func (l *ledger) lastRemoved() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.last
}

func (l *ledger) snapshot() Stats {
	l.mu.Lock()
	defer l.mu.Unlock()

	s := l.stats
	s.Saved = maps.Clone(l.stats.Saved)

	return s
}

// profile is the cache economics of one provider and model, as multiples of its base input price.
type profile struct {
	Name string // where the numbers came from
	// Read and Write price a cached and a cache-written token against an uncached one; Write 1 means no premium.
	Read, Write float64
	// TTL is how long an unused entry is assumed to live; an unknown TTL is taken long, since calling a warm cache cold
	// would break it.
	TTL time.Duration
	// Known is false when the prices are guesses; then prunes wait for a cold cache or an invalidation.
	Known bool
}

// Model is the part of PiG's model metadata a profile reads; prices are per million tokens, zero on a subscription.
type Model struct {
	Provider, ID                 string
	Input, CacheRead, CacheWrite float64
}

// The Anthropic prompt cache TTLs and write premiums (platform.claude.com/docs/en/build-with-claude/prompt-caching).
const (
	shortTTL         = 5 * time.Minute
	longTTL          = time.Hour
	anthropicWrite5m = 1.25
	anthropicWrite1h = 2.0

	providerClaudeBridge = "claude"
)

// anthropicRead is the cache read multiple of the Claude families whose rate is not the usual 0.1x.
var anthropicRead = []struct { //nolint:gochecknoglobals // read-only table
	prefix string
	read   float64
}{
	{"claude-fable-5-1", 0.025},
	{"claude-fable-5-2", 0.025},
	{"claude-mythos-5-1", 0.025},
	{"claude-mythos-5-2", 0.025},
	{"claude-opus-5-5", 0.05},
	{"claude-sonnet-5-5", 0.05},
}

// resolve picks the profile of a model; observedTTL, the TTL of the last cache write (0 when none), wins over every
// assumption.
func resolve(m Model, observedTTL time.Duration) profile {
	p := resolveDefault(m)

	if observedTTL > 0 {
		p.TTL = observedTTL

		if isClaude(m) {
			p.Write = anthropicWrite5m
			if observedTTL >= longTTL {
				p.Write = anthropicWrite1h
			}
		}
	}

	return p
}

func resolveDefault(m Model) profile {
	switch {
	case m.Provider == providerClaudeBridge:
		// Claude Code on a subscription caches the main conversation for one hour within plan usage; the bridge reports
		// no prices, so the Claude table is used.
		return profile{
			Name: "claude (subscription, 1h)", Read: claudeRead(m.ID), Write: anthropicWrite1h, TTL: longTTL,
			Known: true,
		}
	case isClaude(m):
		return profile{
			Name: m.Provider + " (Claude, 5m)", Read: claudeRead(m.ID), Write: anthropicWrite5m, TTL: shortTTL,
			Known: true,
		}
	case m.Input > 0 && m.CacheRead > 0:
		write := 1.0
		if m.CacheWrite > 0 {
			write = m.CacheWrite / m.Input
		}

		return profile{
			Name: m.Provider + " (registry prices)", Read: m.CacheRead / m.Input, Write: write, TTL: longTTL,
			Known: true,
		}
	default:
		return profile{
			Name: m.Provider + " (unknown cache pricing)", Read: defaultRead, Write: anthropicWrite5m, TTL: longTTL,
		}
	}
}

// isClaude covers OpenCode Zen and Go too: they serve Claude through an Anthropic-compatible endpoint at its prices.
func isClaude(m Model) bool { return strings.HasPrefix(baseID(m.ID), "claude-") }

func claudeRead(id string) float64 {
	id = baseID(id)

	for _, r := range anthropicRead {
		if strings.HasPrefix(id, r.prefix) {
			return r.read
		}
	}

	return defaultRead
}

// baseID drops a provider prefix ("anthropic/") and a context suffix ("[1m]").
func baseID(id string) string {
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}

	if i := strings.Index(id, "["); i >= 0 {
		id = id[:i]
	}

	return strings.ToLower(id)
}

// observedTTL reads the TTL from one response's usage: a 1-hour write means the 1-hour TTL, any other write the
// 5-minute one. ok is false when the response wrote nothing or did not break the write down.
func observedTTL(cacheWrite, cacheWrite1h int, has1h bool) (time.Duration, bool) {
	switch {
	case cacheWrite <= 0 || !has1h:
		return 0, false
	case cacheWrite1h > 0:
		return longTTL, true
	default:
		return shortTTL, true
	}
}

const (
	thousand  = 1000
	percentOf = 100
)

// StatusText is the footer status: what the last request pruned and what waits, "prune off" when paused, or "" for
// nothing to show.
func (s *State) StatusText() string {
	s.mu.Lock()
	pending, pendingToks, paused := s.pending, s.pendingToks, s.paused
	s.mu.Unlock()

	if paused {
		return "prune off"
	}

	text := ""
	if saved := s.ledger.lastRemoved(); saved > 0 {
		text = "pruned " + Short(saved)
	}

	if pending > 0 {
		text = strings.TrimSpace(text + " " + glyphSeparator + " pending " + Short(pendingToks))
	}

	return text
}

// Short is a token count for the footer: 850, 12.3k.
func Short(tokens int) string {
	if tokens >= thousand {
		return fmt.Sprintf("%.1fk", float64(tokens)/thousand)
	}

	return strconv.Itoa(tokens)
}

// Figures are what the report publishes, flat.
type Figures struct {
	Enabled, Paused bool
	Requests        int

	ProfileName        string
	Read, Write        float64
	TTL                time.Duration
	TTLObserved, Known bool

	CacheState     string // warm, cold, invalidated or unknown
	LastResponseAt int64  // Unix milliseconds

	Results                  map[string]int // applied prunes by kind
	LastRequest, Tokens      int
	ByKind                   map[string]int
	FreeBatches, WarmBatches int

	PendingResults, PendingTokens int

	Apply, Warm bool
	Reason      string

	CapEnabled, CapActive, Compacting bool
	MaxTokens, Window, Used           int
	Percent                           float64
	Compactions                       int

	CompressEnabled bool
	CompressResults int
}

// Figures collects the figures.
func (s *State) Figures(window int, used *int) Figures {
	cfg := s.cfg.get()
	st := s.ledger.snapshot()
	counts := s.ledger.counts()

	s.mu.Lock()
	f := Figures{
		Enabled: cfg.Enabled, Paused: s.paused, Requests: st.Requests, PendingResults: s.pending,
		PendingTokens: s.pendingToks, Apply: s.verdict.Apply, Warm: s.verdict.Warm, Reason: s.verdict.Reason,
		Compacting: s.capping, Compactions: s.compactions,
	}
	prof, observed, invalidated, at := s.prof, s.ttl > 0, s.invalidated, s.lastAt
	s.mu.Unlock()

	f.ProfileName, f.Read, f.Write, f.TTL = prof.Name, prof.Read, prof.Write, prof.TTL
	f.TTLObserved, f.Known = observed, prof.Known
	f.CacheState, f.LastResponseAt = cacheState(prof, at, invalidated)
	f.Results, f.LastRequest, f.Tokens, f.ByKind = counts, s.ledger.lastRemoved(), st.total(), st.Saved
	f.FreeBatches, f.WarmBatches = st.FreeApplies, st.WarmApplies
	f.CompressEnabled, f.CompressResults = cfg.Compress.Enabled, counts[kindCompress]
	f.CapEnabled, f.MaxTokens, f.Window = cfg.ContextCap.Enabled, cfg.ContextCap.MaxTokens, window
	f.CapActive = window > cfg.ContextCap.MaxTokens

	if used != nil {
		f.Used = *used
		f.Percent = float64(*used) * percentOf / float64(cfg.ContextCap.MaxTokens)
	}

	return f
}

// cacheState says whether the cache is warm, cold, invalidated anyway, or unknown before any response, and when the
// last response came (Unix milliseconds).
func cacheState(prof profile, at time.Time, invalidated bool) (state string, lastResponseAt int64) {
	switch {
	case invalidated:
		return "invalidated", at.UnixMilli()
	case at.IsZero():
		return "unknown", 0
	case time.Since(at) > prof.TTL+coldSlack:
		return "cold", at.UnixMilli()
	default:
		return "warm", at.UnixMilli()
	}
}

// Changed reports whether body differs from the last one it was given.
func (s *State) Changed(body []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	same := bytes.Equal(body, s.lastBytes)
	s.lastBytes = body

	return !same
}

// Forget makes the next Changed report a change, so the report is published again when asked for.
func (s *State) Forget() {
	s.mu.Lock()
	s.lastBytes = nil
	s.mu.Unlock()
}

// Pruned is one tool call whose result the last request carried as a placeholder: what the restore overlay lists.
type Pruned struct {
	ID     string
	Tool   string
	Target string // the file the call read or wrote, "" for other calls
	Kind   string
	Turn   int
	Tokens int
}

// ErrNotPruned reports a restore of a call that has no applied prune.
var ErrNotPruned = errors.New("not pruned")

// Pruned is the calls the last request carried as placeholders, oldest first.
func (s *State) Pruned() []Pruned {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.pruned)
}

// Unprune restores the full result of call id from the next request on and keeps it from being pruned again.
func (s *State) Unprune(id string) (Entry, error) {
	e, ok := s.ledger.unprune(id)
	if !ok {
		return Entry{}, fmt.Errorf("restore %q: %w", id, ErrNotPruned)
	}

	s.mu.Lock()
	s.pruned = slices.DeleteFunc(s.pruned, func(p Pruned) bool { return p.ID == id })
	s.mu.Unlock()

	return e, nil
}

// prunedCalls are the calls of conv whose results plan replaced, in the order they were made.
func prunedCalls(conv *conversation, l *ledger, replaced map[int]string) []Pruned {
	var out []Pruned

	for _, x := range conv.Calls {
		_, kind, ok := l.get(x.ID)
		if !ok || x.Result < 0 {
			continue
		}

		if _, done := replaced[x.Result]; !done {
			continue
		}

		out = append(out, Pruned{ID: x.ID, Tool: x.Tool, Target: x.path(), Kind: kind, Turn: x.Turn, Tokens: x.Tokens})
	}

	return out
}

// Settings files: the global one, <agentDir>/pig-crush/prune.json, which the /settings page edits, and the project one,
// <workspace>/.pi/crush-cache-aware-prune.json, whose keys win.
const (
	globalFile     = "prune.json"
	projectFile    = "crush-cache-aware-prune.json"
	oldProjectFile = "crush-prune.json"

	// MinCap is the smallest cap: the smallest compaction trigger Anthropic's server-side compaction accepts.
	MinCap = 50_000

	defaultErrorTurns = 4
	defaultMinTokens  = 200
	defaultHorizon    = 10
	defaultMargin     = 2
	defaultCap        = 350_000
)

// Settings is the merged configuration. Decoding a file into Defaults() overwrites only the keys it sets.
type Settings struct {
	Enabled    bool       `json:"enabled"`
	Strategies strategies `json:"strategies"`
	Protect    protect    `json:"protect"`
	Gate       gate       `json:"gate"`
	ContextCap contextCap `json:"contextCap"`
	Compress   compress   `json:"compress"`
}

type strategies struct {
	Dedupe        bool     `json:"dedupe"`
	DedupeTools   []string `json:"dedupeTools"`
	Superseded    bool     `json:"superseded"`
	Errors        bool     `json:"errors"`
	ErrorMinTurns int      `json:"errorMinTurns"` // user turns a failure must be old
}

type protect struct {
	RecentTurns int      `json:"recentTurns"`
	Tools       []string `json:"tools"` // added to protectedTools, not replacing them
	Paths       []string `json:"paths"` // globs of files whose reads are never pruned
	MinTokens   int      `json:"minTokens"`
}

type gate struct {
	Horizon    int     `json:"horizon"`
	Margin     float64 `json:"margin"`
	WarmPrunes bool    `json:"warmPrunes"`
}

type contextCap struct {
	Enabled   bool `json:"enabled"`
	MaxTokens int  `json:"maxTokens"`
}

type compress struct {
	Enabled bool `json:"enabled"` // registers the tool; takes effect at the next session
}

// protectedTools are never pruned: their results carry state the model acts on (plans, to-dos, subagent reports,
// answers, notes) or are the edit history itself.
var protectedTools = []string{ //nolint:gochecknoglobals // read-only list
	"agent_spawn", "agent_status", CompressTool, "ask", "edit", "memory_edit", "skill", "todo", "write",
}

// Defaults is the built-in configuration.
func Defaults() Settings {
	return Settings{
		Enabled: true,
		Strategies: strategies{
			Dedupe: true, DedupeTools: []string{"find", "grep", "ls", "read"}, Superseded: true, Errors: true,
			ErrorMinTurns: defaultErrorTurns,
		},
		Protect: protect{
			RecentTurns: defaultErrorTurns, Tools: []string{}, Paths: []string{}, MinTokens: defaultMinTokens,
		},
		Gate:       gate{Horizon: defaultHorizon, Margin: defaultMargin, WarmPrunes: true},
		ContextCap: contextCap{Enabled: true, MaxTokens: defaultCap},
	}
}

// fix replaces values that cannot work with the defaults.
func (s *Settings) fix() {
	d := Defaults()

	if s.Strategies.ErrorMinTurns < 1 {
		s.Strategies.ErrorMinTurns = d.Strategies.ErrorMinTurns
	}

	if s.Protect.RecentTurns < 0 {
		s.Protect.RecentTurns = d.Protect.RecentTurns
	}

	if s.Gate.Horizon < 1 {
		s.Gate.Horizon = d.Gate.Horizon
	}

	if s.Gate.Margin < 1 {
		s.Gate.Margin = d.Gate.Margin
	}

	if s.ContextCap.MaxTokens < MinCap {
		s.ContextCap.MaxTokens = d.ContextCap.MaxTokens
	}
}

func (s *Settings) protectedTools() map[string]bool {
	tools := map[string]bool{}

	for _, name := range slices.Concat(protectedTools, s.Protect.Tools) {
		tools[name] = true
	}

	return tools
}

// load merges the defaults with each existing file in order.
func load(paths ...string) (Settings, error) {
	s := Defaults()

	var errs []error

	for _, file := range paths {
		data, err := os.ReadFile(file) //nolint:gosec // the extension's own settings files
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			errs = append(errs, fmt.Errorf("read %s: %w", file, err))

			continue
		}

		err = json.Unmarshal(data, &s)
		if err != nil {
			errs = append(errs, fmt.Errorf("decode %s: %w", file, err))
		}
	}

	s.fix()

	return s, errors.Join(errs...)
}

// GlobalPath is the global settings file the /settings page edits.
func GlobalPath(agentDir string) string { return filepath.Join(agentDir, "pig-crush", globalFile) }

// ProjectPath is the project settings file of the workspace at cwd, whose keys win over the global file's.
func ProjectPath(cwd string) string {
	file := filepath.Join(cwd, ".pi", projectFile)
	if fileExists(file) {
		return file
	}

	if old := filepath.Join(cwd, ".pi", oldProjectFile); fileExists(old) {
		return old
	}

	return file
}

func fileExists(name string) bool {
	_, err := os.Stat(name)

	return err == nil
}

// settingsPaths are the files in reading order; an empty directory is left out.
func settingsPaths(agentDir, cwd string) []string {
	var paths []string

	if agentDir != "" {
		paths = append(paths, GlobalPath(agentDir))
	}

	if cwd != "" {
		paths = append(paths, ProjectPath(cwd))
	}

	return paths
}

// source reads the settings files and rereads them when one changed, so a change made in /settings applies to the next
// request.
type source struct {
	mu    sync.Mutex // guards every field
	paths []string
	stamp string
	cur   Settings
	err   error
}

// stampOf identifies the files' state: each path with its modification time and size.
func stampOf(paths []string) string {
	var stamp strings.Builder

	for _, p := range paths {
		info, err := os.Stat(p)
		if err == nil {
			fmt.Fprintf(&stamp, "%s|%d|%d;", p, info.ModTime().UnixNano(), info.Size())
		}
	}

	return stamp.String()
}

// use points the source at paths and reads them now.
func (r *source) use(paths []string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.paths, r.stamp = paths, ""
	r.refresh()
}

// get is the current settings, read again when a file changed.
func (r *source) get() Settings {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.paths != nil && stampOf(r.paths) != r.stamp {
		r.refresh()
	}

	if r.cur.Strategies.DedupeTools == nil {
		r.cur = Defaults()
	}

	return r.cur
}

func (r *source) refresh() {
	r.stamp = stampOf(r.paths)
	r.cur, r.err = load(r.paths...)
}

func (r *source) failure() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.err
}

// CompressTool is the optional tool that replaces earlier outputs with the model's summary.
const CompressTool = "crush_compress"

// ErrSubcommand reports an unsupported prune command.
var ErrSubcommand = errors.New("unknown /prune subcommand")

// State is one process's pruning state; a session change resets it.
type State struct {
	cfg    source
	ledger *ledger

	mu          sync.Mutex // guards every field below
	paused      bool       // /prune off
	invalidated bool       // the cached prefix is lost anyway; the next request applies pending prunes
	forced      bool       // /prune now
	ttl         time.Duration
	verdict     verdict
	pending     int // prunes waiting for the gate, and the tokens they would remove
	pendingToks int
	lastAt      time.Time // the last assistant message's timestamp
	prof        profile
	capping     bool // a context cap compaction runs
	compactions int  // compactions the cap started
	lastBytes   []byte
	pruned      []Pruned // the calls the last request carried as placeholders
}

// NewState returns a state with the defaults; call UseSettings to read the files.
func NewState() *State { return &State{ledger: newLedger()} }

// UseSettings reads the global file in agentDir and the project file in cwd, and again whenever one changes.
func (s *State) UseSettings(agentDir, cwd string) { s.cfg.use(settingsPaths(agentDir, cwd)) }

// SettingsFailure is why the settings files could not be read; nil when they could.
func (s *State) SettingsFailure() error { return s.cfg.failure() }

// CompressEnabled reports the compress.enabled setting.
func (s *State) CompressEnabled() bool { return s.cfg.get().Compress.Enabled }

// Restore resets the state and rebuilds the ledger from the session's entries (SDK entries as raw JSON), so a resumed
// session sends the same placeholders and its cached prefix still matches.
func (s *State) Restore(raws []json.RawMessage) {
	s.ledger.reset()

	s.mu.Lock()
	s.paused, s.forced, s.invalidated, s.ttl, s.lastAt = false, false, false, 0, time.Time{}
	s.pending, s.pendingToks, s.verdict, s.pruned = 0, 0, verdict{}, nil
	s.mu.Unlock()

	var saved []Entry

	var latest *Stats

	for _, raw := range raws {
		var e struct {
			Type       string          `json:"type"`
			CustomType string          `json:"customType"`
			Data       json.RawMessage `json:"data"`
		}
		if json.Unmarshal(raw, &e) != nil || e.Type != "custom" {
			continue
		}

		switch e.CustomType {
		case EntryType:
			var en Entry
			if json.Unmarshal(e.Data, &en) == nil {
				saved = append(saved, en)
			}
		case StatsType:
			var st Stats
			if json.Unmarshal(e.Data, &st) == nil {
				latest = &st
			}
		default:
		}
	}

	s.ledger.restore(saved, latest)
}

// Invalidate records that the cached prefix is lost anyway (a compaction, a model change), so pending prunes ride along
// on the next request.
func (s *State) Invalidate() {
	s.mu.Lock()
	s.invalidated = true
	s.mu.Unlock()
}

// Command applies a silent /prune subcommand: now, on or off.
func (s *State) Command(sub string) error {
	sub = strings.TrimSpace(sub)

	switch sub {
	case "now":
		s.mu.Lock()
		s.forced = true
		s.mu.Unlock()
	case "on", pruneOff:
		s.mu.Lock()
		s.paused = sub == pruneOff
		s.mu.Unlock()
	default:
		return fmt.Errorf("%w %q: use now, on or off", ErrSubcommand, sub)
	}

	return nil
}

// Request is one model request as PiG is about to send it.
type Request struct {
	Messages        []any
	Model           Model
	CurrentProvider string
	CurrentModel    string
}

// Result is what to do with a request: send Messages when it is not nil, and save Save when it is not nil.
type Result struct {
	Messages []any
	Save     *Entry
}

// Rewrite rewrites the messages of one request. Applied prunes are always re-applied, so the prefix the cache holds
// never changes back; new proposals are applied only when the gate allows it, otherwise they stay pending.
func (s *State) Rewrite(r Request) Result {
	if len(r.Messages) == 0 {
		return Result{}
	}

	cfg := s.cfg.get()
	conv := index(r.Messages)

	s.mu.Lock()
	deciding := cfg.Enabled && !s.paused
	ttl := s.ttl
	s.mu.Unlock()

	prof := resolve(r.Model, ttl)
	m := s.moment(r, conv)
	out := run(conv, cfg, s.ledger, prof, m, deciding)

	s.mu.Lock()
	s.prof = prof

	if deciding {
		s.verdict = out.Verdict
		s.pending, s.pendingToks = len(out.Fresh), out.FreshTokens

		if out.Verdict.Apply {
			s.pending, s.pendingToks = 0, 0
		}

		// An invalidation or /prune now covers this request only; a later request has a warm cache again.
		s.invalidated, s.forced = false, false
	}

	s.mu.Unlock()

	var res Result

	applied := deciding && out.Verdict.Apply && len(out.Fresh) > 0

	if applied {
		en := s.ledger.apply(out.Fresh, out.FreshKinds)
		res.Save = &en
	}

	s.ledger.request(out.Removed, applied, out.Verdict.Warm)

	pruned := prunedCalls(conv, s.ledger, out.Replace)

	s.mu.Lock()
	s.pruned = pruned
	s.mu.Unlock()

	if len(out.Replace) > 0 {
		res.Messages = replace(r.Messages, out.Replace)
	}

	return res
}

// MessageEnd learns the cache TTL in use from a finished message's usage.
func (s *State) MessageEnd(data map[string]any) {
	msg := object(data["message"])
	if msg["role"] != roleAssistant {
		return
	}

	usage := object(msg["usage"])
	write, _ := number(usage["cacheWrite"])
	write1h, has1h := number(usage["cacheWrite1h"])

	if ttl, ok := observedTTL(int(write), int(write1h), has1h); ok {
		s.mu.Lock()
		s.ttl = ttl
		s.mu.Unlock()
	}
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

// StatsToSave are the cumulative statistics to store once per agent run; ok is false before any request.
func (s *State) StatsToSave() (stats Stats, ok bool) {
	st := s.ledger.snapshot()

	return st, st.Requests > 0
}

// moment reads the cache state from the conversation: the idle time since the last assistant message and whether the
// model changed since it.
func (s *State) moment(r Request, conv *conversation) moment {
	s.mu.Lock()
	m := moment{Invalidated: s.invalidated, Forced: s.forced}
	s.mu.Unlock()

	for _, raw := range slices.Backward(conv.Messages) {
		msg := object(raw)
		if msg["role"] != roleAssistant {
			continue
		}

		if ms, ok := number(msg["timestamp"]); ok && ms > 0 {
			at := time.UnixMilli(int64(ms))
			m.Since = time.Since(at)

			s.mu.Lock()
			s.lastAt = at
			s.mu.Unlock()
		}

		provider, name := value.As[string](msg["provider"]), value.As[string](msg["model"])

		if name != "" && (name != r.CurrentModel || (provider != "" && provider != r.CurrentProvider)) {
			m.Invalidated = true
		}

		break
	}

	return m
}

// Kinds of prune, for the statistics.
const (
	kindDuplicate  = "duplicate"
	kindSuperseded = "superseded"
	kindFailed     = "failed"
	kindCompress   = "compress"
)

// reason says why a result can go; the placeholder shows it to the model.
type reason string

const (
	reasonDuplicate  reason = "the same call was made again later; its newer result is below"
	reasonSuperseded reason = "a later read or write of this file replaced it"
	reasonFailed     reason = "the call failed several turns ago"
)

func (r reason) kind() string {
	switch r {
	case reasonDuplicate:
		return kindDuplicate
	case reasonSuperseded:
		return kindSuperseded
	case reasonFailed:
		return kindFailed
	default:
		return "other"
	}
}

//nolint:gochecknoglobals // read-only tables: tools that read a file, and tools that replace a whole file
var (
	readTools  = map[string]bool{"read": true, "read_file": true, "view": true}
	writeTools = map[string]bool{"write": true, "write_file": true, "create": true}
)

// find returns the prunable calls by ID.
func find(c *conversation, s Settings) map[string]reason {
	found := map[string]reason{}
	protected := s.protectedTools()
	firstOpenTurn := c.Turns - s.Protect.RecentTurns + 1

	eligible := func(x *call) bool {
		return x.Result >= 0 && x.Turn < firstOpenTurn && !protected[x.Tool] && x.Tokens >= s.Protect.MinTokens &&
			!protectedPath(x.path(), s.Protect.Paths)
	}

	if s.Strategies.Dedupe {
		dedupe(c, s.Strategies.DedupeTools, eligible, found)
	}

	if s.Strategies.Superseded {
		superseded(c, eligible, found)
	}

	if s.Strategies.Errors {
		for _, x := range c.Calls {
			if x.IsError && c.Turns-x.Turn >= s.Strategies.ErrorMinTurns && eligible(x) {
				found[x.ID] = reasonFailed
			}
		}
	}

	return found
}

// dedupe proposes every successful call that a later successful identical call repeats.
func dedupe(c *conversation, tools []string, eligible func(*call) bool, found map[string]reason) {
	allowed := map[string]bool{}
	for _, t := range tools {
		allowed[t] = true
	}

	latest := map[string]*call{}

	for _, x := range c.Calls {
		if allowed[x.Tool] && x.Result >= 0 && !x.IsError {
			latest[x.key()] = x
		}
	}

	for _, x := range c.Calls {
		if !allowed[x.Tool] || x.IsError {
			continue
		}

		if last := latest[x.key()]; last != nil && last != x && eligible(x) {
			addReason(found, x.ID, reasonDuplicate)
		}
	}
}

// superseded proposes a read that a later successful whole-file read or write of the same file replaced.
func superseded(c *conversation, eligible func(*call) bool, found map[string]reason) {
	for i, x := range c.Calls {
		if !readTools[x.Tool] || x.IsError || x.path() == "" {
			continue
		}

		for _, later := range c.Calls[i+1:] {
			if later.IsError || later.Result < 0 || cleanPath(later.path()) != cleanPath(x.path()) {
				continue
			}

			if replaces(later) && eligible(x) {
				addReason(found, x.ID, reasonSuperseded)

				break
			}
		}
	}
}

// replaces reports whether a successful call supersedes earlier reads of its file.
func replaces(c *call) bool { return writeTools[c.Tool] || (readTools[c.Tool] && c.wholeFile()) }

// addReason keeps the first reason found.
func addReason(found map[string]reason, id string, r reason) {
	if _, ok := found[id]; !ok {
		found[id] = r
	}
}

func cleanPath(p string) string {
	if p == "" {
		return ""
	}

	return path.Clean(strings.ReplaceAll(p, "\\", "/"))
}

func protectedPath(p string, globs []string) bool {
	if p == "" {
		return false
	}

	p = cleanPath(p)

	for _, g := range globs {
		if match(g, p) {
			return true
		}
	}

	return false
}

// match is glob matching with `*` and `?` inside a path segment and `**` across segments.
func match(pattern, name string) bool {
	if !strings.Contains(pattern, "/") {
		ok, _ := path.Match(pattern, path.Base(name))

		return ok
	}

	segments := func(s string) []string { return strings.Split(strings.TrimPrefix(s, "/"), "/") }

	return matchSegments(segments(pattern), segments(name))
}

func matchSegments(pattern, name []string) bool {
	for len(pattern) > 0 {
		if pattern[0] == "**" {
			for i := 0; i <= len(name); i++ {
				if matchSegments(pattern[1:], name[i:]) {
					return true
				}
			}

			return false
		}

		if len(name) == 0 {
			return false
		}

		if ok, _ := path.Match(pattern[0], name[0]); !ok {
			return false
		}

		pattern, name = pattern[1:], name[1:]
	}

	return len(name) == 0
}
