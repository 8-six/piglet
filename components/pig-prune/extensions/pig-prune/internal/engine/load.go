package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//nolint:cyclop // one switch over the validated settings keys
func setSetting(s *Settings, key string, val any) {
	switch key {
	case "enabled":
		s.Enabled = asBool(val)
	case "strategies.dedupe":
		s.Strategies.Dedupe = asBool(val)
	case "strategies.dedupeTools":
		s.Strategies.DedupeTools = asStrings(val)
	case "strategies.superseded":
		s.Strategies.Superseded = asBool(val)
	case "strategies.errors":
		s.Strategies.Errors = asBool(val)
	case "strategies.errorMinTurns":
		s.Strategies.ErrorMinTurns = asInt(val)
	case "protect.recentTurns":
		s.Protect.RecentTurns = asInt(val)
	case "protect.tools":
		s.Protect.Tools = asStrings(val)
	case "protect.paths":
		s.Protect.Paths = asStrings(val)
	case "protect.minTokens":
		s.Protect.MinTokens = asInt(val)
	case "gate.horizon":
		s.Gate.Horizon = asInt(val)
	case "gate.margin":
		s.Gate.Margin = asNumber(val)
	case "gate.warmPrunes":
		s.Gate.WarmPrunes = asBool(val)
	case "contextCap.enabled":
		s.ContextCap.Enabled = asBool(val)
	case "contextCap.maxTokens":
		s.ContextCap.MaxTokens = asInt(val)
	case "compress.enabled":
		s.Compress.Enabled = asBool(val)
	case "recall.enabled":
		s.Recall.Enabled = asBool(val)
	default:
	}
}

type diagnostics struct {
	errs    []error
	texts   []string
	unknown []string
}

func (d *diagnostics) addError(err error) {
	d.errs = append(d.errs, err)
	d.texts = append(d.texts, err.Error())
}

func (d *diagnostics) addUnknown(key string, err error) {
	d.errs = append(d.errs, err)
	d.texts = append(d.texts, err.Error())
	d.unknown = append(d.unknown, key)
}

func (d *diagnostics) err() error { return errors.Join(d.errs...) }

func flattenLeaves(prefix string, m map[string]any, out map[string]any) {
	for k, v := range m {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}

		child, isObject := v.(map[string]any)
		if isObject && knownPrefix(key) {
			flattenLeaves(key, child, out)

			continue
		}

		out[key] = v
	}
}

func knownPrefix(key string) bool {
	for full := range settingFields {
		if strings.HasPrefix(full, key+".") {
			return true
		}
	}

	return false
}

func applyFile(s *Settings, file string, data []byte, d *diagnostics) {
	var root any

	err := json.Unmarshal(data, &root)
	if err != nil {
		d.addError(fmt.Errorf("decode %s: %w", file, err))

		return
	}

	m, ok := root.(map[string]any)
	if !ok {
		d.addError(fmt.Errorf("decode %s: %w", file, errNotObject))

		return
	}

	leaves := map[string]any{}
	flattenLeaves("", m, leaves)

	keys := make([]string, 0, len(leaves))
	for key := range leaves {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	for _, key := range keys {
		def, known := settingFields[key]
		if !known {
			d.addUnknown(key, fmt.Errorf("%s: %w %q", file, errUnknownKey, key))

			continue
		}

		val, err := def.validate(leaves[key])
		if err != nil {
			d.addError(fmt.Errorf("%s: %s %w", file, key, err))

			continue
		}

		setSetting(s, key, val)
	}
}

// loadDetailed merges the defaults with each existing file in order, recording per-field fallbacks.
func loadDetailed(paths ...string) (Settings, diagnostics) {
	s := Defaults()

	var d diagnostics

	for _, file := range paths {
		data, err := os.ReadFile(file) //nolint:gosec // the extension's own settings files
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			d.addError(fmt.Errorf("read %s: %w", file, err))

			continue
		}

		applyFile(&s, file, data, &d)
	}

	return s, d
}

func load(paths ...string) (Settings, error) {
	s, d := loadDetailed(paths...)

	return s, d.err()
}

// GlobalPath is the global settings file the /settings page edits.
func GlobalPath(agentDir string) string { return filepath.Join(agentDir, "pig-prune", globalFile) }

// ProjectPath is the project settings file of the workspace at cwd, whose keys win over the global file's.
func ProjectPath(cwd string) string { return filepath.Join(cwd, ".pi", projectFile) }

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
