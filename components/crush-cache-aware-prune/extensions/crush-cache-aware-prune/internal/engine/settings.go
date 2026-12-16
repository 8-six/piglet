package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Settings files: the global one, <agentDir>/pig-crush/prune.json, which the /settings page edits, and the project one,
// <workspace>/.pi/crush-cache-aware-prune.json, whose keys win.
const (
	globalFile     = "prune.json"
	projectFile    = "crush-cache-aware-prune.json"
	oldProjectFile = "crush-prune.json"

	defaultErrorTurns = 4
	defaultMinTokens  = 200
	defaultHorizon    = 10
	defaultMargin     = 2
	maxCap            = 1_000_000
	maxMinTokens      = 10_000
	maxHorizon        = 100
	maxMargin         = 20
	maxTurns          = 50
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
	Enabled bool `json:"enabled"`
	// MaxTokens is an explicit cap; zero derives the cap from the model's window and PiG's compaction reserve.
	MaxTokens int `json:"maxTokens"`
}

type compress struct {
	Enabled bool `json:"enabled"` // registers the tool; takes effect at the next session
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
		ContextCap: contextCap{Enabled: true},
	}
}

func (s Settings) protectedTools() map[string]bool {
	tools := map[string]bool{}

	for _, name := range slices.Concat(protectedTools, s.Protect.Tools) {
		tools[name] = true
	}

	return tools
}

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

// Validation errors recorded in diagnostics and returned from /prune set and /prune reload.
var (
	errNotBool        = errors.New("must be true or false")
	errNotInt         = errors.New("must be an integer")
	errNotNumber      = errors.New("must be a number")
	errNotList        = errors.New("must be an array of strings")
	errUnknownKind    = errors.New("unknown field type")
	errOutOfRange     = errors.New("must be in range")
	errNotObject      = errors.New("top level must be an object")
	errUnknownKey     = errors.New("unknown key")
	errNoSettingsFile = errors.New("no settings file location")
)

func (d fieldDef) validate(raw any) (any, error) {
	switch d.kind {
	case kindBool:
		v, ok := raw.(bool)
		if !ok {
			return nil, errNotBool
		}

		return v, nil
	case kindInt:
		v, ok := asFloat(raw)
		if !ok || math.Trunc(v) != v {
			return nil, errNotInt
		}

		return d.within(int(v))
	case kindNumber:
		v, ok := asFloat(raw)
		if !ok {
			return nil, errNotNumber
		}

		return d.withinFloat(v)
	case kindList:
		list, ok := asStringList(raw)
		if !ok {
			return nil, errNotList
		}

		return list, nil
	default:
		return nil, errUnknownKind
	}
}

func (d fieldDef) within(n int) (any, error) {
	if float64(n) < d.min || float64(n) > d.max {
		return nil, fmt.Errorf("%w from %g to %g", errOutOfRange, d.min, d.max)
	}

	return n, nil
}

func (d fieldDef) withinFloat(n float64) (any, error) {
	if n < d.min || n > d.max {
		return nil, fmt.Errorf("%w from %g to %g", errOutOfRange, d.min, d.max)
	}

	return n, nil
}

func asFloat(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

func asStringList(raw any) ([]string, bool) {
	switch v := raw.(type) {
	case []string:
		return slices.Clone(v), true
	case []any:
		out := make([]string, 0, len(v))

		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}

			out = append(out, s)
		}

		return out, true
	default:
		return nil, false
	}
}

func asBool(v any) bool {
	b, _ := v.(bool)

	return b
}

func asInt(v any) int {
	n, _ := v.(int)

	return n
}

func asNumber(v any) float64 {
	f, _ := v.(float64)

	return f
}

func asStrings(v any) []string {
	s, _ := v.([]string)

	return s
}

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
	mu     sync.Mutex // guards every field
	paths  []string
	stamp  string
	cur    Settings
	loaded bool
	diags  diagnostics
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
	r.refreshLocked()
}

// reload rereads the files now, even when their stamps did not change.
func (r *source) reload() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.refreshLocked()

	return r.diags.err()
}

// get is the current settings, read again when a file changed.
func (r *source) get() Settings {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.loaded {
		r.cur = Defaults()
		r.loaded = true

		return r.cur
	}

	if r.paths != nil && stampOf(r.paths) != r.stamp {
		r.refreshLocked()
	}

	return r.cur
}

func (r *source) refreshLocked() {
	r.stamp = stampOf(r.paths)
	r.cur, r.diags = loadDetailed(r.paths...)
	r.loaded = true
}

func (r *source) failure() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.diags.err()
}

func (r *source) errors() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.diags.texts)
}

func (r *source) unknownKeys() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.diags.unknown)
}

func (r *source) writePath() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.paths) == 0 {
		return ""
	}

	return r.paths[0]
}

// Set writes one key in the first settings file (the global prune.json when there is an agent directory).
func (r *source) Set(key, value string) error {
	def, ok := settingFields[key]
	if !ok {
		return fmt.Errorf("%w %q", ErrUnknownSetting, key)
	}

	val, err := parseSettingValue(def, value)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}

	path := r.writePath()
	if path == "" {
		return errNoSettingsFile
	}

	doc := Doc{}

	data, readErr := os.ReadFile(path) //nolint:gosec // the extension's own settings file
	if readErr == nil {
		_ = json.Unmarshal(data, &doc) // a broken file is replaced by the new value
	}

	setDoc(doc, strings.Split(key, "."), val)

	err = writeDoc(path, doc)
	if err != nil {
		return err
	}

	r.mu.Lock()
	r.refreshLocked()
	r.mu.Unlock()

	return nil
}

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
