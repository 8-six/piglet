package crush

import (
	"slices"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestAtToken(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		col       int
		want      string
		start     int
		wantFound bool
	}{
		{"bare at", "@", 1, "@", 0, true},
		{"word", "see @com", 8, "@com", 4, true},
		{"cursor mid word", "see @commit now", 8, "@com", 4, true},
		{"mail address", "me@host", 7, "", 0, false},
		{"space after at", "@ x", 3, "", 0, false},
		{"no at", "hello", 5, "", 0, false},
		{"wide char before", "é @a", 4, "@a", 2, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, start, ok := atToken(tt.line, tt.col)
			if got != tt.want || start != tt.start || ok != tt.wantFound {
				t.Errorf("atToken = %q, %d, %v; want %q, %d, %v", got, start, ok, tt.want, tt.start, tt.wantFound)
			}
		})
	}
}

func TestSkillItemsRankPrefixFirst(t *testing.T) {
	skills := []skillInfo{{"review-code", "r"}, {"commit", "c"}, {"recommit", "x"}, {"debug", "d"}}

	found := skillItems(skills, "com")
	got := make([]string, 0, len(found))

	for _, item := range found {
		got = append(got, item.Value)
	}

	if want := []string{"@commit", "@recommit"}; !slices.Equal(got, want) {
		t.Errorf("items = %q, want %q", got, want)
	}

	if all := skillItems(skills, ""); len(all) != 4 || all[0].Value != "@commit" || all[0].Description != "c" {
		t.Errorf("empty query = %v", all)
	}
}

func TestApplySkillMovesTheCommandToTheStart(t *testing.T) {
	item := sdk.AutocompleteItem{Value: "@commit", Label: "@commit"}

	tests := []struct {
		name     string
		lines    []string
		line     int
		col      int
		want     []string
		wantLine int
		wantCol  int
	}{
		{"alone", []string{"@com"}, 0, 4, []string{"/skill:commit "}, 0, 14},
		{"after text", []string{"fix this @co bug"}, 0, 12, []string{"/skill:commit fix this  bug"}, 0, 23},
		{"second line", []string{"a", "b @c"}, 1, 4, []string{"/skill:commit a", "b "}, 1, 2},
		{"replaces a skill", []string{"/skill:old x @c"}, 0, 15, []string{"/skill:commit x "}, 0, 16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := applySkill(tt.lines, tt.line, tt.col, item)
			if !slices.Equal(got.Lines, tt.want) || got.CursorLine != tt.wantLine || got.CursorCol != tt.wantCol {
				t.Errorf("applySkill = %q (%d,%d), want %q (%d,%d)", got.Lines, got.CursorLine, got.CursorCol,
					tt.want, tt.wantLine, tt.wantCol)
			}
		})
	}
}

func TestIsSkillItem(t *testing.T) {
	if !isSkillItem(sdk.AutocompleteItem{Value: "@a", Label: "@a"}) {
		t.Error("a skill item is not recognised")
	}

	if isSkillItem(sdk.AutocompleteItem{Value: "@src/a.go", Label: "a.go"}) {
		t.Error("a file item is taken for a skill")
	}
}
