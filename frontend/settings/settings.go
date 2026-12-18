// Package settings reads truffle's own settings file, <agentDir>/truffle/settings.json.
package settings

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/working"
)

// Defaults of the rows and times a setting leaves unset.
const (
	DefaultToolLines     = 10 // Crush's responseContextHeight
	DefaultThinkingLines = 10
	DefaultToastSeconds  = 3 // auto-dismiss 3s

	// DefaultSidebarWidth is the sidebar's width unless set; MinSidebarWidth and MaxSidebarWidth bound it.
	DefaultSidebarWidth = 40
	MinSidebarWidth     = 24
	MaxSidebarWidth     = 60

	maxLines   = 200
	maxSeconds = 600

	// SidebarNever keeps the compact header at any size; any other value is the automatic layout.
	SidebarNever = "never"
	// SidebarComposer is the composer layout: no sidebar and no header, the chat in a centred column, and the editor
	// in a framed composer that carries the header's details on its top border.
	SidebarComposer = "composer"
)

// Settings is the file's content. A pointer marks a flag that is on unless the file turns it off.
type Settings struct {
	// ToolLines is how many rows of a tool card show before it collapses.
	ToolLines int `json:"toolLines,omitempty"`
	// ThinkingLines is how many rows of a thinking box show before it collapses.
	ThinkingLines int `json:"thinkingLines,omitempty"`
	// Sidebar is "auto" (the sidebar when the terminal is large enough), "never", or "composer" (the layout built
	// around the editor, without the sidebar).
	Sidebar string `json:"sidebar,omitempty"`
	// SidebarWidth is the sidebar's width in cells, padding included.
	SidebarWidth int `json:"sidebarWidth,omitempty"`
	// GitMarks shows the git status after the branch.
	GitMarks *bool `json:"gitMarks,omitempty"`
	// HelpStatus shows extension statuses, such as plan usage, in the help row.
	HelpStatus *bool `json:"helpStatus,omitempty"`
	// ToastSeconds is how long a notice stays over the help row.
	ToastSeconds int `json:"toastSeconds,omitempty"`
	// GitSeconds is how often truffle-core looks at the working tree; only the extension reads it.
	GitSeconds int `json:"gitSeconds,omitempty"`
	// WorkingAnimation is the preset of the indicator shown while PiG works; "" is shimmer.
	WorkingAnimation string `json:"workingAnimation,omitempty"`
	// WorkingLabel is the indicator's text; "" is "Working".
	WorkingLabel string `json:"workingLabel,omitempty"`
	// SidebarContrast is "dim" (the sidebar recedes; also "") or "normal".
	SidebarContrast string `json:"sidebarContrast,omitempty"`
	// UsageStyle is "compact" (also "") or "card".
	UsageStyle string `json:"usageStyle,omitempty"`
	// ImageBlocks collapses a pasted image's path into one block; on unless the file turns it off.
	ImageBlocks *bool `json:"imageBlocks,omitempty"`
	// ThemeSwatches shows a row of each theme's colours in the theme picker; on unless the file turns it off.
	ThemeSwatches *bool `json:"themeSwatches,omitempty"`
	// ToolBlocks is "compact" (also "") or "full".
	ToolBlocks string `json:"toolBlocks,omitempty"`
	// ContextGrid is "blocks" (also ""), "compact" or "off".
	ContextGrid string `json:"contextGrid,omitempty"`
	// QuotaFetch lets truffle-core's quota package ask a provider for its quota; off unless the file turns it
	// on.
	QuotaFetch *bool `json:"quotaFetch,omitempty"`
	// QuotaOpenRouter enables OpenRouter quota requests.
	QuotaOpenRouter *bool `json:"quotaOpenRouter,omitempty"`
	// QuotaAnthropic enables Anthropic quota requests.
	QuotaAnthropic *bool `json:"quotaAnthropic,omitempty"`
	// QuotaKimi, QuotaZai, QuotaSynthetic, QuotaGrok, QuotaOllama, QuotaOpenCodeGo and QuotaCommandCode enable the
	// quota requests of those providers; off unless the file turns them on.
	QuotaKimi        *bool `json:"quotaKimi,omitempty"`
	QuotaZai         *bool `json:"quotaZai,omitempty"`
	QuotaSynthetic   *bool `json:"quotaSynthetic,omitempty"`
	QuotaGrok        *bool `json:"quotaGrok,omitempty"`
	QuotaOllama      *bool `json:"quotaOllama,omitempty"`
	QuotaOpenCodeGo  *bool `json:"quotaOpenCodeGo,omitempty"`
	QuotaCommandCode *bool `json:"quotaCommandCode,omitempty"`
	// QuotaChipColour controls warning colours in the help row.
	QuotaChipColour *bool `json:"quotaChipColour,omitempty"`
	// QuotaChipResets shows each window's time to reset in the help row chip; on unless the file turns it off.
	QuotaChipResets *bool `json:"quotaChipResets,omitempty"`
	// QuotaWarnAt and QuotaCriticalAt are usage percentages for chip warnings.
	QuotaWarnAt     int `json:"quotaWarnAt,omitempty"`
	QuotaCriticalAt int `json:"quotaCriticalAt,omitempty"`
	// QuotaMinutes is the time between two fetches; 0 is the default.
	QuotaMinutes int `json:"quotaMinutes,omitempty"`
	// QuotaCredits, QuotaModels, QuotaHistory and QuotaAnalytics show those sections of the Quota overlay; on unless
	// the file turns them off.
	QuotaCredits   *bool `json:"quotaCredits,omitempty"`
	QuotaModels    *bool `json:"quotaModels,omitempty"`
	QuotaHistory   *bool `json:"quotaHistory,omitempty"`
	QuotaAnalytics *bool `json:"quotaAnalytics,omitempty"`
	// LiveUsage updates the sidebar's context, speed and cache while a message streams; on unless turned off.
	LiveUsage *bool `json:"liveUsage,omitempty"`
	// PinnedModels are the `provider/id` specs the model overlay lists first and Next and Previous Model cycle first.
	PinnedModels []string `json:"pinnedModels,omitempty"`
}

// Choices of SidebarContrast and UsageStyle.
const (
	ContrastDim    = "dim"
	ContrastNormal = "normal"
	UsageCompact   = "compact"
	UsageCard      = "card"
	BlocksCompact  = "compact"
	BlocksFull     = "full"
	GridBlocks     = "blocks"
	GridCompact    = "compact"
	GridOff        = "off"
)

const (
	fileMode = 0o600
	dirMode  = 0o750
)

// Path is the settings file under the agent directory; "" when the directory is unknown.
func Path(agentDir string) string {
	if agentDir == "" {
		return ""
	}

	return filepath.Join(agentDir, "truffle", "settings.json")
}

// Reader parses the file again only when its time or size changed. The zero value is ready.
type Reader struct {
	path    string
	modTime time.Time
	size    int64
	current Settings
	loaded  bool // a file was read since the path last had none
}

// Read returns the settings at path, the defaults when the file is missing or broken, and whether they differ from the
// previous call's.
func (r *Reader) Read(path string) (Settings, bool) {
	info, err := os.Stat(path)
	if path == "" || err != nil {
		had := r.loaded
		*r = Reader{path: path}

		return Settings{}, had
	}

	if r.path == path && r.modTime.Equal(info.ModTime()) && r.size == info.Size() {
		return r.current, false
	}

	var next Settings

	data, err := os.ReadFile(path) //nolint:gosec // truffle's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &next) // malformed input keeps the zero value
	}

	*r = Reader{path: path, modTime: info.ModTime(), size: info.Size(), current: next, loaded: true}

	return next, true
}

// Write replaces the file whole through a temporary file, so a reader never sees half of it.
func Write(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(path), dirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	tmp := path + ".tmp"

	err = os.WriteFile(tmp, append(data, '\n'), fileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, path)
	if err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}

// Load reads the file at path; a missing or broken file is the defaults.
func Load(path string) Settings {
	var s Settings

	data, err := os.ReadFile(path) //nolint:gosec // truffle's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &s) // malformed input keeps the zero value
	}

	return s
}

// Page is one tab of /settings. File is the JSON file the fields live in, and Note is a line about where it is saved.
type Page struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Order int    `json:"order"`
	File  string `json:"file"`
	Note  string `json:"note,omitempty"`
	// Project is a workspace file whose keys win over File's: the page shows its value for them, marked, and still
	// writes File.
	Project string  `json:"project,omitempty"`
	Groups  []Group `json:"groups"`
}

// Group is a titled run of fields.
type Group struct {
	Title  string  `json:"title"`
	Fields []Field `json:"fields"`
}

// Sorted returns the pages by Order, keeping the given order between equal ones, without the pages that have no title
// or no file to write to.
func Sorted(pages []Page) []Page {
	kept := make([]Page, 0, len(pages))

	for _, p := range pages {
		if p.Title != "" && p.File != "" {
			kept = append(kept, p)
		}
	}

	slices.SortStableFunc(kept, func(a, b Page) int { return a.Order - b.Order })

	return kept
}

// Fields are the page's fields in order, without the group titles.
func (p Page) Fields() []Field {
	var out []Field

	for _, g := range p.Groups {
		out = append(out, g.Fields...)
	}

	return out
}

// ApplyField sets the field to v in the page's file; a value equal to the field's default clears the key.
func ApplyField(p Page, f Field, v any) error {
	doc := LoadDoc(p.File)

	if v != nil && f.equal(v, f.Default) {
		v = nil
	}

	doc.Set(f.Key, v)

	return WriteDoc(p.File, doc)
}

// Doc is a page's JSON file as nested maps. A missing or broken file is an empty one.
type Doc map[string]any

// LoadDoc reads the file at path.
func LoadDoc(path string) Doc {
	doc := Doc{}

	data, err := os.ReadFile(path) //nolint:gosec // the extension's own settings file
	if err == nil && json.Unmarshal(data, &doc) != nil {
		doc = Doc{}
	}

	return doc
}

// Get is the value at the dotted key.
func (d Doc) Get(key string) (any, bool) {
	var cur any = map[string]any(d)

	for part := range strings.SplitSeq(key, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}

		if cur, ok = m[part]; !ok {
			return nil, false
		}
	}

	return cur, true
}

// Set puts v at the dotted key, creating the maps on the way; a nil v deletes the key and the maps it leaves empty.
func (d Doc) Set(key string, v any) {
	parts := strings.Split(key, ".")

	if v == nil {
		deleteAt(d, parts)

		return
	}

	cur := map[string]any(d)

	for _, part := range parts[:len(parts)-1] {
		next, ok := cur[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[part] = next
		}

		cur = next
	}

	cur[parts[len(parts)-1]] = v
}

func deleteAt(m map[string]any, parts []string) {
	if len(parts) == 1 {
		delete(m, parts[0])

		return
	}

	child, ok := m[parts[0]].(map[string]any)
	if !ok {
		return
	}

	deleteAt(child, parts[1:])

	if len(child) == 0 {
		delete(m, parts[0])
	}
}

// WriteDoc replaces the file whole through a temporary file, so a reader never sees half of it.
func WriteDoc(path string, d Doc) error {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}

	err = os.MkdirAll(filepath.Dir(path), dirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	tmp := path + ".tmp"

	err = os.WriteFile(tmp, append(data, '\n'), fileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, path)
	if err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}

// Errors a field's text can fail with.
var (
	ErrRange = errors.New("out of range")
	ErrType  = errors.New("unknown field type")
)

// The types of a Field. A list is a JSON array of strings, typed as comma separated text.
const (
	TypeBool = "bool"
	TypeInt  = "int"
	TypeList = "list"

	TypeString = "string"
)

// Field is one setting of a page.
type Field struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Help    string `json:"help"`
	Type    string `json:"type"`
	Min     int    `json:"min,omitempty"`
	Max     int    `json:"max,omitempty"`
	Step    int    `json:"step,omitempty"`
	Unit    string `json:"unit,omitempty"`
	Default any    `json:"default"`
}

// Typed reports whether the field is typed into an input: ints, lists and text are, a bool only toggles.
func (f Field) Typed() bool { return f.Type == TypeInt || f.Type == TypeList || f.Type == TypeString }

// Current is the value in doc, or the default when the key is absent or has another type.
func (f Field) Current(doc Doc) any {
	if v, ok := doc.Get(f.Key); ok && f.valid(v) {
		return f.normal(v)
	}

	return f.normal(f.Default)
}

// Overridden reports whether project, a workspace file read after the page's own, sets the field to a valid value,
// which then wins over the page's file.
func (f Field) Overridden(project Doc) bool {
	v, ok := project.Get(f.Key)

	return ok && f.valid(v)
}

// IsDefault reports whether the field has its default value.
func (f Field) IsDefault(doc Doc) bool { return f.equal(f.Current(doc), f.Default) }

// Shown is the value as the row prints it.
func (f Field) Shown(doc Doc) string { return f.text(f.Current(doc)) }

// Input is the value as the input starts out: a list as comma separated text.
func (f Field) Input(doc Doc) string {
	if f.Type == TypeList {
		return strings.Join(asStrings(f.Current(doc)), ", ")
	}

	return fmt.Sprint(f.Current(doc))
}

// Next is the value one step from the current one: a bool flips, an int moves by Step and stays in its bounds, and
// anything else stays as it is.
func (f Field) Next(doc Doc, dir int) any {
	cur := f.Current(doc)

	switch f.Type {
	case TypeBool:
		on, _ := cur.(bool)

		return !on
	case TypeInt:
		n, _ := cur.(int)

		return f.clamp(n + dir*max(f.Step, 1))
	default: // a list is typed, so a step leaves it as it is
		return cur
	}
}

// Parse reads typed text as the field's value, or says why it is not one.
func (f Field) Parse(text string) (any, error) {
	text = strings.TrimSpace(text)

	switch f.Type {
	case TypeInt:
		n, err := strconv.Atoi(text)
		if err != nil || n != f.clamp(n) {
			return nil, fmt.Errorf("%w: %s", ErrRange, f.rangeText())
		}

		return n, nil
	case TypeList:
		var items []string

		for part := range strings.SplitSeq(text, ",") {
			if part = strings.TrimSpace(part); part != "" && !slices.Contains(items, part) {
				items = append(items, part)
			}
		}

		return items, nil
	case TypeString:
		return text, nil
	case TypeBool:
		return text == "true", nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrType, f.Type)
	}
}

func (f Field) equal(a, b any) bool {
	a, b = f.normal(a), f.normal(b)
	if f.Type == TypeList {
		return slices.Equal(asStrings(a), asStrings(b))
	}

	return a == b
}

func (f Field) rangeText() string {
	if f.Max == 0 {
		return fmt.Sprintf("%s must be a number from %d", f.Label, f.Min)
	}

	return fmt.Sprintf("%s must be a number from %d to %d", f.Label, f.Min, f.Max)
}

func (f Field) clamp(n int) int {
	n = max(n, f.Min)
	if f.Max > 0 {
		n = min(n, f.Max)
	}

	return n
}

// valid reports whether v has the shape the field's type needs.
func (f Field) valid(v any) bool {
	switch f.Type {
	case TypeBool:
		_, ok := v.(bool)

		return ok
	case TypeInt:
		n, ok := v.(float64)
		_, integer := v.(int)

		return integer || (ok && n == float64(int(n)))
	case TypeList:
		_, ok := v.([]any)
		_, strs := v.([]string)

		return ok || strs
	case TypeString:
		_, ok := v.(string)

		return ok
	default:
		return false
	}
}

// normal turns what JSON decoded into the Go types the field works in: int for numbers and []string for lists.
func (f Field) normal(v any) any {
	switch f.Type {
	case TypeInt:
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		default:
			return 0
		}
	case TypeList:
		return asStrings(v)
	case TypeString:
		text, _ := v.(string)

		return text
	default:
		return v
	}
}

func (f Field) text(v any) string {
	v = f.normal(v)

	switch f.Type {
	case TypeBool:
		if on, ok := v.(bool); ok && on {
			return "on"
		}

		return "off"
	case TypeList:
		if items := asStrings(v); len(items) > 0 {
			return strings.Join(items, ", ")
		}

		return "none"
	case TypeString:
		if text, _ := v.(string); text != "" {
			return text
		}

		return "none"
	case TypeInt:
		n, _ := v.(int)
		if f.Unit != "" {
			return format.Tokens(n) + " " + f.Unit
		}

		return strconv.Itoa(n)
	default:
		return fmt.Sprint(v)
	}
}

func asStrings(v any) []string {
	switch list := v.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))

		for _, item := range list {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}

		return out
	default:
		return nil
	}
}

// PageReader loads files again only when their time or size changed. The zero value is ready.
type PageReader struct {
	seen map[string]seenFile
}

type seenFile struct {
	modTime time.Time
	size    int64
	doc     Doc
}

// Read is the document at path.
func (r *PageReader) Read(path string) Doc {
	info, err := os.Stat(path)
	if err != nil {
		delete(r.seen, path)

		return Doc{}
	}

	if s, ok := r.seen[path]; ok && s.modTime.Equal(info.ModTime()) && s.size == info.Size() {
		return s.doc
	}

	if r.seen == nil {
		r.seen = map[string]seenFile{}
	}

	doc := LoadDoc(path)
	r.seen[path] = seenFile{modTime: info.ModTime(), size: info.Size(), doc: doc}

	return doc
}

// Defaults and bounds of the quota refresh, in minutes.
const (
	DefaultQuotaMinutes = 5
	defaultWarnAt       = 70
	defaultCriticalAt   = 90
	maxPercent          = 100
	MinQuotaMinutes     = 1
	MaxQuotaMinutes     = 60
)

// ChipColour reports whether quota warnings use colour.
func (s Settings) ChipColour() bool { return s.QuotaChipColour == nil || *s.QuotaChipColour }

// ChipResets reports whether the help row chip shows the time left to each window's reset.
func (s Settings) ChipResets() bool { return s.QuotaChipResets == nil || *s.QuotaChipResets }

// WarnAt is the warning threshold in percent.
func (s Settings) WarnAt() int { return min(max(cmp.Or(s.QuotaWarnAt, defaultWarnAt), 1), maxPercent) }

// CriticalAt is the critical threshold in percent.
func (s Settings) CriticalAt() int {
	return min(max(cmp.Or(s.QuotaCriticalAt, defaultCriticalAt), 1), maxPercent)
}

// FetchQuota reports whether a provider may be asked for its quota; off unless the file says so.
func (s Settings) FetchQuota() bool { return s.QuotaFetch != nil && *s.QuotaFetch }

// QuotaEvery is the minutes between two fetches.
func (s Settings) QuotaEvery() int {
	return min(max(cmp.Or(s.QuotaMinutes, DefaultQuotaMinutes), MinQuotaMinutes), MaxQuotaMinutes)
}

// ShowLiveUsage reports whether the sidebar's figures follow a streaming message.
func (s Settings) ShowLiveUsage() bool { return s.LiveUsage == nil || *s.LiveUsage }

// HiddenQuotaSections names the sections of the Quota overlay the settings turn off.
func (s Settings) HiddenQuotaSections() map[string]bool {
	hidden := map[string]bool{}

	for name, shown := range map[string]*bool{
		"credits": s.QuotaCredits, "models": s.QuotaModels, "history": s.QuotaHistory, "analytics": s.QuotaAnalytics,
	} {
		if shown != nil && !*shown {
			hidden[name] = true
		}
	}

	return hidden
}

// quotaSpecs are the settings of the Quota overlay, the quota fetch and the live sidebar figures.
func quotaSpecs() []Spec {
	minutes := numberSpec("quotaMinutes", "Quota refresh", " min", DefaultQuotaMinutes, MaxQuotaMinutes, nil,
		Settings.QuotaEvery, func(s *Settings, n int) { s.QuotaMinutes = number(strconv.Itoa(n), DefaultQuotaMinutes) })
	minutes.Min = MinQuotaMinutes

	return []Spec{
		boolSpec("quotaChipColour", "Quota chip colour", Settings.ChipColour,
			func(s *Settings, v *bool) { s.QuotaChipColour = v }),
		boolSpec("quotaChipResets", "Quota chip reset times", Settings.ChipResets,
			func(s *Settings, v *bool) { s.QuotaChipResets = v }),
		numberSpec("quotaWarnAt", "Quota warning threshold", "%", defaultWarnAt, maxPercent, nil, Settings.WarnAt,
			func(s *Settings, n int) { s.QuotaWarnAt = n }),
		numberSpec("quotaCriticalAt", "Quota critical threshold", "%", defaultCriticalAt, maxPercent, nil,
			Settings.CriticalAt, func(s *Settings, n int) { s.QuotaCriticalAt = n }),
		{
			ID: "quotaFetch", Label: "Fetch quota from Codex", Kind: Bool, Default: valueFalse,
			get: func(s Settings) string { return strconv.FormatBool(s.FetchQuota()) },
			set: func(s *Settings, v string) {
				s.QuotaFetch = nil

				if v == valueTrue {
					on := true
					s.QuotaFetch = &on
				}
			},
		},
		fetchSpec("quotaOpenRouter", "Fetch quota from OpenRouter", func(s *Settings) **bool { return &s.QuotaOpenRouter }),
		fetchSpec("quotaAnthropic", "Fetch quota from Anthropic", func(s *Settings) **bool { return &s.QuotaAnthropic }),
		fetchSpec("quotaKimi", "Fetch quota from Kimi Code", func(s *Settings) **bool { return &s.QuotaKimi }),
		fetchSpec("quotaZai", "Fetch quota from Z.ai", func(s *Settings) **bool { return &s.QuotaZai }),
		fetchSpec("quotaSynthetic", "Fetch quota from Synthetic", func(s *Settings) **bool { return &s.QuotaSynthetic }),
		fetchSpec("quotaGrok", "Fetch quota from Grok", func(s *Settings) **bool { return &s.QuotaGrok }),
		fetchSpec("quotaOllama", "Fetch quota from Ollama Cloud", func(s *Settings) **bool { return &s.QuotaOllama }),
		fetchSpec("quotaOpenCodeGo", "Fetch quota from OpenCode Go",
			func(s *Settings) **bool { return &s.QuotaOpenCodeGo }),
		fetchSpec("quotaCommandCode", "Fetch quota from CommandCode",
			func(s *Settings) **bool { return &s.QuotaCommandCode }),
		minutes,
		boolSpec("quotaCredits", "Quota: credits and spend", shown("credits"),
			func(s *Settings, v *bool) { s.QuotaCredits = v }),
		boolSpec("quotaModels", "Quota: models", shown("models"), func(s *Settings, v *bool) { s.QuotaModels = v }),
		boolSpec("quotaHistory", "Quota: history", shown("history"), func(s *Settings, v *bool) { s.QuotaHistory = v }),
		boolSpec("quotaAnalytics", "Quota: analytics", shown("analytics"),
			func(s *Settings, v *bool) { s.QuotaAnalytics = v }),
		boolSpec("liveUsage", "Live sidebar figures", Settings.ShowLiveUsage,
			func(s *Settings, v *bool) { s.LiveUsage = v }),
	}
}

// shown reads whether a quota section is shown.
func shown(section string) func(Settings) bool {
	return func(s Settings) bool { return !s.HiddenQuotaSections()[section] }
}

// fetchSpec is a provider's quota toggle: off unless the file turns it on. field points at the setting's key.
func fetchSpec(id, label string, field func(*Settings) **bool) Spec {
	return Spec{
		ID: id, Label: label, Kind: Bool, Default: valueFalse,
		get: func(s Settings) string {
			on := *field(&s)

			return strconv.FormatBool(on != nil && *on)
		},
		set: func(s *Settings, v string) {
			target := field(s)
			*target = nil

			if v == valueTrue {
				on := true
				*target = &on
			}
		},
	}
}

// Kind is how a setting is edited.
type Kind int

// The kinds of setting.
const (
	Bool   Kind = iota // toggles
	Enum               // cycles through Choices
	Number             // steps by Step between Min and Max, or is typed
	Text               // is typed
)

const (
	valueTrue   = "true"
	valueFalse  = "false"
	sidebarAuto = "auto"

	maxGitSeconds = 3600
)

// Spec describes one setting of the file: how it reads, validates and changes.
type Spec struct {
	ID, Label, Help string
	Kind            Kind
	Choices         []string // Enum
	Min, Max        int      // Number
	Step            int      // Number, at least 1
	Steps           []int    // Number, fixed values Next steps through and wraps around; empty means Step
	Unit            string   // Number, shown after the value
	Default         string   // the value the setting has when the file leaves it out
	get             func(Settings) string
	set             func(*Settings, string) // takes a validated value, the default clearing the key
}

// valueError is a value a setting does not accept, worded for the dialog.
type valueError string

func (e valueError) Error() string { return string(e) }

// Value is the setting's value as shown, without the unit.
func (sp Spec) Value(cur Settings) string { return sp.get(cur) }

// Shown is Value with its unit.
func (sp Spec) Shown(cur Settings) string {
	value := sp.get(cur)
	if sp.Kind == Bool {
		if value == valueTrue {
			return "on"
		}

		return "off"
	}

	if sp.Kind == Number && strings.TrimSpace(sp.Unit) != "" {
		return value + " " + strings.TrimSpace(sp.Unit)
	}

	return value + sp.Unit
}

// IsDefault reports that the setting has its default value.
func (sp Spec) IsDefault(cur Settings) bool { return sp.get(cur) == sp.Default }

// Validate checks value for the setting's kind and returns it in its canonical form.
func (sp Spec) Validate(value string) (string, error) {
	value = strings.TrimSpace(value)

	switch sp.Kind {
	case Bool:
		if value != valueTrue && value != valueFalse {
			return "", valueError(sp.Label + " must be true or false")
		}
	case Enum:
		if !slices.Contains(sp.Choices, value) {
			return "", valueError(sp.Label + " must be one of " + strings.Join(sp.Choices, ", "))
		}
	case Number:
		return sp.validateNumber(value)
	case Text:
		if value == "" {
			return sp.Default, nil
		}
	default:
	}

	return value, nil
}

// Apply validates value and sets it on cur.
func (sp Spec) Apply(cur *Settings, value string) error {
	value, err := sp.Validate(value)
	if err != nil {
		return err
	}

	sp.set(cur, value)

	return nil
}

// Reset gives the setting its default.
func (sp Spec) Reset(cur *Settings) { sp.set(cur, sp.Default) }

// Next is the value dir steps (-1 or 1) from cur: a bool flips, an enum wraps around and a number moves to the next
// of Steps, wrapping at its ends, or by Step within its bounds. A text has no steps and returns its value.
func (sp Spec) Next(cur Settings, dir int) string {
	value := sp.get(cur)

	switch sp.Kind { //nolint:exhaustive // a text has no steps
	case Bool:
		if value == valueTrue {
			return valueFalse
		}

		return valueTrue
	case Enum:
		at := max(slices.Index(sp.Choices, value), 0)

		return sp.Choices[(at+dir+len(sp.Choices))%len(sp.Choices)]
	case Number:
		n, _ := strconv.Atoi(value) // a malformed count stays 0

		if len(sp.Steps) > 0 {
			return strconv.Itoa(stepList(sp.Steps, n, dir))
		}

		return strconv.Itoa(min(max(n+dir*max(sp.Step, 1), sp.Min), sp.Max))
	default:
		return value
	}
}

// stepList is the first step past cur in dir, wrapping around at the ends of steps.
func stepList(steps []int, cur, dir int) int {
	if dir < 0 {
		for _, step := range slices.Backward(steps) {
			if step < cur {
				return step
			}
		}

		return steps[len(steps)-1]
	}

	for _, step := range steps {
		if step > cur {
			return step
		}
	}

	return steps[0]
}

func (sp Spec) validateNumber(value string) (string, error) {
	n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(value, strings.TrimSpace(sp.Unit))))
	if err != nil || n < sp.Min || n > sp.Max {
		return "", valueError(fmt.Sprintf("%s must be a number from %d to %d", sp.Label, sp.Min, sp.Max))
	}

	return strconv.Itoa(n), nil
}

// Specs lists the settings in the order they show.
func Specs() []Spec {
	specs := slices.Concat(baseSpecs(), appearanceSpecs(), quotaSpecs())
	for i := range specs {
		specs[i].Help = specHelp[specs[i].ID]
	}

	return specs
}

//nolint:gochecknoglobals // descriptions for the settings table
var specHelp = map[string]string{
	"toolLines": "Maximum visible lines in a tool card.", "thinkingLines": "Maximum visible lines in the thinking box.",
	"sidebar":      "Show the sidebar automatically, never, or use the composer layout without it.",
	"sidebarWidth": "Width of the sidebar in terminal cells.",
	"gitMarks":     "Show Git status marks in the sidebar.", "helpStatus": "Show status indicators in the help row.",
	"toastSeconds":     "Time notices stay visible, in seconds.",
	"gitSeconds":       "Interval between Git status refreshes, in seconds.",
	"workingAnimation": "Choose the animation shown while working.",
	"workingLabel":     "Text shown alongside the working animation.",
	"sidebarContrast":  "Choose dim or normal sidebar contrast.", "usageStyle": "Show usage as compact text or a card.",
	"imageBlocks": "Show images as blocks in chat.", "toolBlocks": "Show compact or full tool blocks.",
	"themeSwatches":   "Show colour swatches in the theme picker.",
	"contextGrid":     "Show context as blocks, compact text, or off.",
	"quotaChipColour": "Colour the quota window nearest its limit.",
	"quotaChipResets": "Show the time left to each quota window's reset in the help row chip.",
	"quotaWarnAt":     "Usage percentage at which the quota chip warns.",
	"quotaCriticalAt": "Usage percentage at which the quota chip is critical.",
	"quotaFetch":      "Allow fetching quota from Codex.", "quotaOpenRouter": "Allow fetching quota from OpenRouter.",
	"quotaAnthropic": "Allow fetching quota from Anthropic.", "quotaKimi": "Allow fetching quota from Kimi Code.",
	"quotaZai": "Allow fetching quota from Z.ai.", "quotaSynthetic": "Allow fetching quota from Synthetic.",
	"quotaGrok": "Allow fetching quota from Grok.", "quotaOllama": "Allow fetching quota from Ollama Cloud.",
	"quotaOpenCodeGo":  "Allow fetching quota from OpenCode Go.",
	"quotaCommandCode": "Allow fetching quota from CommandCode.",
	"quotaMinutes":     "Interval between quota refreshes, in minutes.",
	"quotaCredits":     "Show credits and spend in the quota overlay.",
	"quotaModels":      "Show model usage in the quota overlay.",
	"quotaHistory":     "Show usage history in the quota overlay.",
	"quotaAnalytics":   "Show analytics in the quota overlay.",
	"liveUsage":        "Update sidebar usage figures while a response streams.",
}

func baseSpecs() []Spec {
	lineSteps := []int{5, 10, 15, 20, 30}

	return []Spec{
		numberSpec("toolLines", "Tool card lines", " lines", DefaultToolLines, maxLines, lineSteps,
			func(s Settings) int { return s.ToolRows() }, func(s *Settings, n int) { s.ToolLines = n }),
		numberSpec("thinkingLines", "Thinking box lines", " lines", DefaultThinkingLines, maxLines, lineSteps,
			func(s Settings) int { return s.ThinkingRows() }, func(s *Settings, n int) { s.ThinkingLines = n }),
		{
			ID: "sidebar", Label: "Sidebar", Kind: Enum, Choices: []string{sidebarAuto, SidebarNever, SidebarComposer},
			Default: sidebarAuto,
			get: func(s Settings) string {
				switch {
				case s.ComposerLayout():
					return SidebarComposer
				case s.SidebarAllowed():
					return sidebarAuto
				default:
					return SidebarNever
				}
			},
			set: func(s *Settings, v string) {
				s.Sidebar = ""
				if v == SidebarNever || v == SidebarComposer {
					s.Sidebar = v
				}
			},
		},
		sidebarWidthSpec(),
		boolSpec("gitMarks", "Git status marks", Settings.ShowGit, func(s *Settings, v *bool) { s.GitMarks = v }),
		boolSpec("helpStatus", "Statuses in the help row", Settings.ShowStatuses,
			func(s *Settings, v *bool) { s.HelpStatus = v }),
		numberSpec("toastSeconds", "Notice seconds", "s", DefaultToastSeconds, maxSeconds, []int{2, 3, 5, 10, 30},
			func(s Settings) int { return int(s.ToastLife().Seconds()) }, func(s *Settings, n int) { s.ToastSeconds = n }),
		numberSpec("gitSeconds", "Git refresh seconds", "s", DefaultGitSeconds, maxGitSeconds, []int{1, 3, 5, 10, 30},
			func(s Settings) int { return cmp.Or(s.GitSeconds, DefaultGitSeconds) },
			func(s *Settings, n int) { s.GitSeconds = n }),
		{
			ID: "workingAnimation", Label: "Working animation", Kind: Enum, Choices: working.Presets(),
			Default: working.Normalize(""),
			get:     func(s Settings) string { return s.Animation() },
			set: func(s *Settings, v string) {
				s.WorkingAnimation = v
				if v == working.Normalize("") {
					s.WorkingAnimation = ""
				}
			},
		},
		{
			ID: "workingLabel", Label: "Working label", Kind: Text, Default: working.DefaultLabel,
			get: func(s Settings) string { return s.Label() },
			set: func(s *Settings, v string) {
				s.WorkingLabel = v
				if v == working.DefaultLabel {
					s.WorkingLabel = ""
				}
			},
		},
	}
}

// appearanceSpecs are the settings of the sidebar look.
func appearanceSpecs() []Spec {
	return []Spec{
		{
			ID: "sidebarContrast", Label: "Sidebar contrast", Kind: Enum, Choices: []string{ContrastDim, ContrastNormal},
			Default: ContrastDim,
			get:     Settings.Contrast,
			set: func(s *Settings, v string) {
				s.SidebarContrast = ""
				if v == ContrastNormal {
					s.SidebarContrast = v
				}
			},
		},
		{
			ID: "usageStyle", Label: "Usage style", Kind: Enum, Choices: []string{UsageCompact, UsageCard},
			Default: UsageCompact,
			get:     Settings.Usage,
			set: func(s *Settings, v string) {
				s.UsageStyle = ""
				if v == UsageCard {
					s.UsageStyle = v
				}
			},
		},
		boolSpec("imageBlocks", "Image blocks", Settings.ImageChips, func(s *Settings, v *bool) { s.ImageBlocks = v }),
		{
			ID: "toolBlocks", Label: "Tool blocks", Kind: Enum, Choices: []string{BlocksCompact, BlocksFull},
			Default: BlocksCompact,
			get:     Settings.Blocks,
			set: func(s *Settings, v string) {
				s.ToolBlocks = ""
				if v == BlocksFull {
					s.ToolBlocks = v
				}
			},
		},
		boolSpec("themeSwatches", "Theme swatches", Settings.ShowSwatches,
			func(s *Settings, v *bool) { s.ThemeSwatches = v }),
		{
			ID: "contextGrid", Label: "Context grid", Kind: Enum, Choices: []string{GridBlocks, GridCompact, GridOff},
			Default: GridBlocks,
			get:     Settings.Grid,
			set: func(s *Settings, v string) {
				s.ContextGrid = ""
				if v != GridBlocks {
					s.ContextGrid = v
				}
			},
		},
	}
}

func sidebarWidthSpec() Spec {
	spec := numberSpec("sidebarWidth", "Sidebar width", " cells", DefaultSidebarWidth, MaxSidebarWidth, nil,
		Settings.SidebarCells, func(s *Settings, n int) { s.SidebarWidth = n })
	spec.Min, spec.Step = MinSidebarWidth, 2

	return spec
}

func numberSpec(
	id, label, unit string, fallback, ceiling int, steps []int, get func(Settings) int, set func(*Settings, int),
) Spec {
	return Spec{
		ID: id, Label: label, Kind: Number, Min: 1, Max: ceiling, Step: 1, Steps: steps, Unit: unit,
		Default: strconv.Itoa(fallback),
		get:     func(s Settings) string { return strconv.Itoa(get(s)) },
		set:     func(s *Settings, v string) { set(s, number(v, fallback)) },
	}
}

// DefaultGitSeconds is how often truffle-core looks at the working tree unless told otherwise.
const DefaultGitSeconds = 3

func boolSpec(id, label string, get func(Settings) bool, set func(*Settings, *bool)) Spec {
	return Spec{
		ID: id, Label: label, Kind: Bool, Default: valueTrue,
		get: func(s Settings) string { return strconv.FormatBool(get(s)) },
		set: func(s *Settings, v string) {
			if v == valueTrue {
				set(s, nil)

				return
			}

			off := false
			set(s, &off)
		},
	}
}

// number is value as the file stores it: zero, which omits the key, for the default.
func number(value string, fallback int) int {
	n, _ := strconv.Atoi(value) // a malformed count stays 0
	if n == fallback {
		return 0
	}

	return n
}

// Tab names of the settings dialog; PiG's own settings fall into the first three, truffle's own go in the last.
const (
	TabGeneral = "General"
	TabDisplay = "Display"
	TabImages  = "Images"
	TabTruffle = "Truffle"
)

//nolint:gochecknoglobals // PiG 0.9.5's setting ids by tab; an id that is not listed is General
var tabOf = map[string]string{
	"show-images": TabImages, "image-width-cells": TabImages, "auto-resize-images": TabImages,
	"block-images": TabImages, "theme": TabDisplay, "hide-thinking": TabDisplay, "mermaid-rendering": TabDisplay,
	"show-hardware-cursor": TabDisplay, "editor-padding": TabDisplay, "output-padding": TabDisplay,
	"autocomplete-max-visible": TabDisplay, "clear-on-shrink": TabDisplay, "terminal-progress": TabDisplay,
	"light-theme": TabDisplay, "dark-theme": TabDisplay,
}

// TabFor is the tab of a PiG setting id.
func TabFor(id string) string {
	if tab, ok := tabOf[id]; ok {
		return tab
	}

	return TabGeneral
}

// Grid is ContextGrid, never empty or unknown.
func (s Settings) Grid() string {
	switch s.ContextGrid {
	case GridCompact, GridOff:
		return s.ContextGrid
	default:
		return GridBlocks
	}
}

// ImageChips reports whether a pasted image's path shows as one block.
func (s Settings) ImageChips() bool { return s.ImageBlocks == nil || *s.ImageBlocks }

// ShowSwatches reports whether the theme picker shows each theme's colours.
func (s Settings) ShowSwatches() bool { return s.ThemeSwatches == nil || *s.ThemeSwatches }

// Blocks is ToolBlocks, never empty.
func (s Settings) Blocks() string {
	if s.ToolBlocks == BlocksFull {
		return BlocksFull
	}

	return BlocksCompact
}

// Contrast is SidebarContrast, never empty.
func (s Settings) Contrast() string {
	if s.SidebarContrast == ContrastNormal {
		return ContrastNormal
	}

	return ContrastDim
}

// Usage is UsageStyle, never empty.
func (s Settings) Usage() string {
	if s.UsageStyle == UsageCard {
		return UsageCard
	}

	return UsageCompact
}

// ToolRows is ToolLines or its default.
func (s Settings) ToolRows() int { return rows(s.ToolLines, DefaultToolLines) }

// ThinkingRows is ThinkingLines or its default.
func (s Settings) ThinkingRows() int { return rows(s.ThinkingLines, DefaultThinkingLines) }

// SidebarAllowed reports whether the sidebar may show.
func (s Settings) SidebarAllowed() bool {
	return s.Sidebar != SidebarNever && s.Sidebar != SidebarComposer
}

// ComposerLayout reports whether the frame is the composer layout instead of the sidebar or compact one.
func (s Settings) ComposerLayout() bool { return s.Sidebar == SidebarComposer }

// SidebarCells is SidebarWidth within its bounds, or the default.
func (s Settings) SidebarCells() int {
	if s.SidebarWidth <= 0 {
		return DefaultSidebarWidth
	}

	return min(max(s.SidebarWidth, MinSidebarWidth), MaxSidebarWidth)
}

// ShowGit reports whether git marks show.
func (s Settings) ShowGit() bool { return s.GitMarks == nil || *s.GitMarks }

// ShowStatuses reports whether extension statuses show in the help row.
func (s Settings) ShowStatuses() bool { return s.HelpStatus == nil || *s.HelpStatus }

// Animation is the working indicator's preset, never empty.
func (s Settings) Animation() string { return working.Normalize(s.WorkingAnimation) }

// Label is the working indicator's text, never empty.
func (s Settings) Label() string {
	return cmp.Or(strings.TrimSpace(s.WorkingLabel), working.DefaultLabel)
}

// ToastLife is how long a notice stays.
func (s Settings) ToastLife() time.Duration {
	if s.ToastSeconds <= 0 {
		return DefaultToastSeconds * time.Second
	}

	return time.Duration(min(s.ToastSeconds, maxSeconds)) * time.Second
}

func rows(set, fallback int) int {
	if set <= 0 {
		return fallback
	}

	return min(set, maxLines)
}
