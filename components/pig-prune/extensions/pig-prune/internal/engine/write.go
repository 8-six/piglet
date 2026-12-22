package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ErrUnknownSetting reports a /prune set key that prune.json has no such setting for.
var ErrUnknownSetting = errors.New("unknown setting")

func parseSettingValue(def fieldDef, text string) (any, error) {
	text = strings.TrimSpace(text)

	switch def.kind {
	case kindBool:
		return parseBoolSetting(def, text)
	case kindInt:
		return parseIntegerSetting(def, text)
	case kindNumber:
		return parseNumberSetting(def, text)
	case kindList:
		return parseListSetting(def, text)
	default:
		return nil, errUnknownKind
	}
}

func parseBoolSetting(def fieldDef, text string) (any, error) {
	switch strings.ToLower(text) {
	case "true", "on":
		return def.validate(true)
	case "false", "off":
		return def.validate(false)
	default:
		return nil, errNotBool
	}
}

func parseIntegerSetting(def fieldDef, text string) (any, error) {
	n, err := strconv.Atoi(text)
	if err != nil {
		return nil, errNotInt
	}

	return def.validate(float64(n))
}

func parseNumberSetting(def fieldDef, text string) (any, error) {
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, errNotNumber
	}

	return def.validate(n)
}

func parseListSetting(def fieldDef, text string) (any, error) {
	if strings.HasPrefix(text, "[") {
		var list []any

		err := json.Unmarshal([]byte(text), &list)
		if err != nil {
			return nil, errNotList
		}

		return def.validate(list)
	}

	items := []string{}
	for part := range strings.SplitSeq(text, ",") {
		if part = strings.TrimSpace(part); part != "" && !slices.Contains(items, part) {
			items = append(items, part)
		}
	}

	return def.validate(items)
}

// Doc is a settings file as nested maps, used by /prune set to keep the keys it does not touch.
type Doc map[string]any

func setDoc(d map[string]any, parts []string, value any) {
	cur := d

	for _, part := range parts[:len(parts)-1] {
		next, ok := cur[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[part] = next
		}

		cur = next
	}

	cur[parts[len(parts)-1]] = value
}

func writeDoc(path string, d Doc) error {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}

	dir := filepath.Dir(path)

	err = os.MkdirAll(dir, 0o750)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	tmp := path + ".tmp"

	err = os.WriteFile(tmp, append(data, '\n'), 0o600)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, path)
	if err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}
