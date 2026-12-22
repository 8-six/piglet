// Package modelpolicy builds the Claude model list and the 1M context rules.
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
	// ForceTwoHundredK lists models whose 1M context Claude Code does not serve.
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

// planGatedOneM lists models whose 1M context depends on the plan.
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

// BuildModels returns the registration fields, newest first, without dated aliases.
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
		// Keep thinkingLevelMap for the effort lookup.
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

// ResolveClaudeCodeRuntimeModel adds [1m] only to models known to accept it; others are rejected.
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

// ApplyLongContext sets contextWindow and suffixes 1M models with " 1M".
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

// pendingJSON lists models Claude Code has before pi-ai's catalog. Drop each one when the catalog has it.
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
