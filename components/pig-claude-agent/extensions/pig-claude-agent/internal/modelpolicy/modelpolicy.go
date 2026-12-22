// Package modelpolicy ports the TypeScript model policy: the picker projection of pi-ai's Anthropic catalog, family
// shortcut resolution, and the Claude Code 1M-context rules.
package modelpolicy

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//go:embed catalog.json
var catalogJSON []byte

var (
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	catalogOnce sync.Once
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	catalogEntries []map[string]any
)

// Catalog returns pi-ai's Anthropic catalog entries with every field pi-ai carries.
func Catalog() []map[string]any {
	catalogOnce.Do(func() {
		err := json.Unmarshal(catalogJSON, &catalogEntries)
		if err != nil {
			panic("models: embedded catalog is invalid: " + err.Error())
		}

		catalogEntries = append(catalogEntries, pendingEntries()...)
	})

	return catalogEntries
}

const (
	twoHundredKContext = 200_000
	oneMContext        = 1_000_000
)

// LongContextSettings carries the plan facts that decide whether a [1m] id is served.
type LongContextSettings struct {
	Plan                  string // "pro", "max", "ultra", "team" or "enterprise"
	LongContextExtraUsage bool
	// ForceTwoHundredK lists model ids whose declared 1M context Claude Code turned out not to serve; they stay on the
	// bare id at 200K.
	ForceTwoHundredK []string
}

// RuntimeModel is the id sent to Claude Code and the context window it serves.
type RuntimeModel struct {
	CLIModelID    string
	ContextWindow int
}

// pi-ai ships dated snapshot ids (claude-opus-4-5-20251101, ...) alongside the bare ids.
var datedAlias = regexp.MustCompile(`-20\d{6}$`)

// familyOrder is the display tier: flagship families first, unknown families last.
var familyOrder = []string{"fable", "mythos", "opus", "sonnet", "haiku"} //nolint:gochecknoglobals // read-only table

// measuredOneM holds the [1m] ids verified to serve 1M on every plan.
var measuredOneM = map[string]bool{ //nolint:gochecknoglobals // read-only table
	"claude-fable-5":   true,
	"claude-fable-5-1": true,
	"claude-fable-5-2": true, // native_1m in Claude Code 2.1.321's catalog
	// [1m] probed live on Claude Code 2.1.328: both report contextWindow 1000000.
	"claude-mythos-5-2": true,
	"claude-mythos-5-1": true,

	"claude-opus-5-5":   true,
	"claude-opus-5":     true,
	"claude-opus-4-8":   true,
	"claude-opus-4-7":   true,
	"claude-sonnet-5":   true,
	"claude-sonnet-5-5": true,
	"claude-haiku-5-5":  true,
}

// planGatedOneM holds the measured exceptions: pi-ai declares 1M and the [1m] id works, but only when the plan allows
// it.
var planGatedOneM = map[string]func(LongContextSettings) bool{ //nolint:gochecknoglobals // read-only table
	// [1m] measured 1M on Max plan / extra usage; 429 on Pro without it.
	"claude-opus-4-6": func(s LongContextSettings) bool {
		return slices.Contains([]string{"max", "ultra", "team", "enterprise"}, s.Plan) || s.LongContextExtraUsage
	},
	// [1m] measured 1M with extra usage only.
	"claude-sonnet-4-6": func(s LongContextSettings) bool { return s.LongContextExtraUsage },
}

// versionRank splits a claude id such as claude-opus-4-7 into its family and (major, minor); unparsable parts rank 0.
func versionRank(id string) (family string, major, minor int) {
	parts := strings.Split(id, "-")
	at := func(i int) string {
		if i < len(parts) {
			return parts[i]
		}

		return ""
	}
	major, _ = strconv.Atoi(at(versionMajorPart))
	minor, _ = strconv.Atoi(at(versionMinorPart))

	return at(1), major, minor
}

func familyTier(family string) int {
	if i := slices.Index(familyOrder, family); i >= 0 {
		return i
	}

	return len(familyOrder)
}

// BuildModels projects pi-ai's model entries down to the fields the provider registration expects, newest generation
// first. Dated aliases are dropped. The result shares nothing with the input, which is usually the shared Catalog().
func BuildModels(anthropic []map[string]any) []map[string]any {
	kept := make([]map[string]any, 0, len(anthropic))
	for _, m := range anthropic {
		if id, ok := m["id"].(string); ok && !datedAlias.MatchString(id) {
			kept = append(kept, m)
		}
	}

	slices.SortStableFunc(kept, func(a, b map[string]any) int {
		ida, _ := a["id"].(string)
		idb, _ := b["id"].(string)
		fa, majA, minA := versionRank(ida)
		fb, majB, minB := versionRank(idb)

		return cmp.Or(
			cmp.Compare(familyTier(fa), familyTier(fb)),
			cmp.Compare(majB, majA),
			cmp.Compare(minB, minA),
			strings.Compare(ida, idb),
		)
	})

	out := make([]map[string]any, len(kept))
	for i, m := range kept {
		p := map[string]any{
			"provider": "claude", "cost": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0},
		}
		// thinkingLevelMap is forwarded so pi-ai's per-model overrides stay visible to the effort lookup; a field
		// absent upstream stays absent.
		for _, k := range []string{"id", "name", "reasoning", "input", "contextWindow", "maxTokens", "thinkingLevelMap"} {
			if v, ok := m[k]; ok {
				if f, isNumber := v.(float64); isNumber {
					v = int(f) // token counts; ApplyLongContext writes int too
				}

				p[k] = cloneJSON(v)
			}
		}

		out[i] = p
	}

	return out
}

// cloneJSON deep-copies a JSON-decoded value's maps and slices.
func cloneJSON(v any) any {
	switch v := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(v))
		for k, x := range v {
			m[k] = cloneJSON(x)
		}

		return m
	case []any:
		s := make([]any, len(v))
		for i, x := range v {
			s[i] = cloneJSON(x)
		}

		return s
	}

	return v
}

// ResolveClaudeCodeRuntimeModel applies the measured Claude Agent SDK policy: the [1m] suffix is the only reliable way
// to request 1M context, and an unentitled [1m] id is rejected outright, so only measured-good ids get it.
func ResolveClaudeCodeRuntimeModel(modelID string, s LongContextSettings) RuntimeModel {
	if slices.Contains(s.ForceTwoHundredK, modelID) {
		return RuntimeModel{modelID, twoHundredKContext}
	}

	if measuredOneM[modelID] {
		return RuntimeModel{modelID + "[1m]", oneMContext}
	}

	if gate, ok := planGatedOneM[modelID]; ok && gate(s) {
		return RuntimeModel{modelID + "[1m]", oneMContext}
	}

	return RuntimeModel{modelID, twoHundredKContext}
}

// ClaudeCodeModelID returns the id to request from Claude Code.
func ClaudeCodeModelID(modelID string, s LongContextSettings) string {
	return ResolveClaudeCodeRuntimeModel(modelID, s).CLIModelID
}

// oneMLabel matches a name that already says 1M, so the suffix is not doubled.
var oneMLabel = regexp.MustCompile(`(?i)\b1M\b`)

// ApplyLongContext sets each model's contextWindow to the window the bridge requests and labels 1M models with a " 1M"
// name suffix. Input maps are not mutated.
func ApplyLongContext(models []map[string]any, s LongContextSettings) []map[string]any {
	out := make([]map[string]any, len(models))
	for i, m := range models {
		id, _ := m["id"].(string)
		label, _ := m["name"].(string)

		window := ResolveClaudeCodeRuntimeModel(id, s).ContextWindow
		if window > twoHundredKContext && !oneMLabel.MatchString(label) {
			label += " 1M"
		}

		p := make(map[string]any, len(m))
		maps.Copy(p, m)

		p["contextWindow"] = window
		p["name"] = label
		out[i] = p
	}

	return out
}

// Positions of the major and minor numbers in the match of a model id.
const (
	versionMajorPart = 2
	versionMinorPart = 3
)

// pendingJSON holds models Claude Code ships before pi-ai's catalog does, in pi-ai's entry shape. Drop an entry once a
// regenerated catalog carries its id; TestPendingEntries_LeaveWithTheCatalog fails until that happens.
//
// claude-mythos-5-2 and claude-mythos-5-1: Claude Code 2.1.328's catalog, the Fable entries of the same version under
// the Mythos id (5.1 defaults to 64K output). Both answered a live probe; claude-mythos-5 was refused, so it is not
// listed.
//
//go:embed pending.json
var pendingJSON []byte

func pendingEntries() []map[string]any {
	var entries []map[string]any

	err := json.Unmarshal(pendingJSON, &entries)
	if err != nil {
		panic("models: pending catalog is invalid: " + err.Error())
	}

	return entries
}
