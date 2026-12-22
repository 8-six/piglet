package engine

import (
	"slices"
)

type valueKind int

const (
	kindBool valueKind = iota
	kindInt
	kindNumber
	kindList
)

type fieldDef struct {
	kind     valueKind
	min, max float64
}

// settingFields is the schema of prune.json, mirroring prune.schema.json.
var settingFields = map[string]fieldDef{ //nolint:gochecknoglobals // read-only schema table
	"enabled":                  {kind: kindBool},
	"strategies.dedupe":        {kind: kindBool},
	"strategies.dedupeTools":   {kind: kindList},
	"strategies.superseded":    {kind: kindBool},
	"strategies.errors":        {kind: kindBool},
	"strategies.errorMinTurns": {kind: kindInt, min: 1, max: maxTurns},
	"protect.recentTurns":      {kind: kindInt, min: 0, max: maxTurns},
	"protect.tools":            {kind: kindList},
	"protect.paths":            {kind: kindList},
	"protect.minTokens":        {kind: kindInt, min: 0, max: maxMinTokens},
	"gate.horizon":             {kind: kindInt, min: 1, max: maxHorizon},
	"gate.margin":              {kind: kindNumber, min: 1, max: maxMargin},
	"gate.warmPrunes":          {kind: kindBool},
	"contextCap.enabled":       {kind: kindBool},
	"contextCap.maxTokens":     {kind: kindInt, min: 0, max: maxCap},
	"compress.enabled":         {kind: kindBool},
	"recall.enabled":           {kind: kindBool},
}

// SettingKeys returns the validated setting keys in sorted order, for schema and documentation checks.
func SettingKeys() []string {
	keys := make([]string, 0, len(settingFields))
	for key := range settingFields {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	return keys
}
