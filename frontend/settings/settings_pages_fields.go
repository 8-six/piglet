package settings

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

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

// Field is one setting of a page. Key is a dotted path into the page's file. Min, Max and Step bound an int; a zero Max
// means no upper bound, and a zero Step is one. Default is what the extension uses when the key is absent, and setting
// a field to its default clears the key.
type Field struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Help    string `json:"help"`
	Type    string `json:"type"`
	Min     int    `json:"min,omitempty"`
	Max     int    `json:"max,omitempty"`
	Step    int    `json:"step,omitempty"`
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
		on, _ := cur.(bool) //nolint:revive // a non-bool current counts as off

		return !on
	case TypeInt:
		n, _ := cur.(int) //nolint:revive // a non-int current counts as zero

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
		text, _ := v.(string) //nolint:revive // a non-string counts as empty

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
		if text, _ := v.(string); text != "" { //nolint:revive // a non-string counts as empty
			return text
		}

		return "none"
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
