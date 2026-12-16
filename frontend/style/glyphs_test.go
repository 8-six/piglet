package style

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// glyphExempt are the files that may hold marker runes as literals: the token file itself and the logo, which is brand
// art and not a marker.
//
//nolint:gochecknoglobals // the exempt paths of the scan
var glyphExempt = map[string]bool{"../style/glyphs.go": true, "../sidebar/sidebar_logo.go": true}

func TestGlyphsAreTokens(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || glyphExempt[path] {
			return nil
		}

		return scanGlyphs(t, path)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func scanGlyphs(t *testing.T, path string) error {
	t.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return err
	}

	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if !ok || (literal.Kind != token.STRING && literal.Kind != token.CHAR) {
			return true
		}

		value, err := strconv.Unquote(literal.Value)
		if err != nil {
			return true
		}

		for _, r := range value {
			if r > unicode.MaxASCII && r != ' ' && !unicode.IsLetter(r) {
				t.Errorf("%s: literal glyph %q in %q", fset.Position(literal.Pos()), r, value)

				break
			}
		}

		return true
	})

	return nil
}

func TestMarkerGlyphsAreOneCell(t *testing.T) {
	markers := map[string]string{
		"FocusMarker": FocusMarker, "PreviousMarker": PreviousMarker, "StatusDot": StatusDot,
		"ToolSuccess": ToolSuccess, "ToolError": ToolError, "ModelIcon": ModelIcon, "Times": Times, "StarOn": StarOn,
		"StarOff": StarOff, "Arrow": Arrow, "ResetIcon": ResetIcon, "Ellipsis": Ellipsis, "ImageIcon": ImageIcon,
		"TextIcon": TextIcon, "Minus": Minus, "EmDash": EmDash, "SwatchCell": SwatchCell, "ArrowUp": ArrowUp,
		"ArrowDown": ArrowDown, "ArrowLeft": ArrowLeft, "Cell": Cell, "BarTrack": BarTrack, "BarFill": BarFill,
		"CylonHead": CylonHead, "FrameTopLeft": FrameTopLeft, "FrameTopRight": FrameTopRight,
		"FrameBottomLeft": FrameBottomLeft, "FrameBottomRight": FrameBottomRight, "FrameHorizontal": FrameHorizontal,
		"FrameVertical": FrameVertical, "ScrollbarThumb": ScrollbarThumb,
	}

	for name, glyph := range markers {
		if utf8.RuneCountInString(glyph) != 1 || ansi.StringWidth(glyph) != 1 {
			t.Errorf("%s = %q, want one rune in one cell", name, glyph)
		}
	}
}

func TestGlyphSetsHaveTheirFrames(t *testing.T) {
	tests := []struct {
		name string
		set  string
		want int
	}{
		{"sparkline levels", SparkLevels, 8},
		{"bars spinner", SpinnerBars, 7},
		{"dots spinner", SpinnerDots, 10},
		{"pulse spinner", SpinnerPulse, 25},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := utf8.RuneCountInString(tt.set); got != tt.want {
				t.Errorf("%d glyphs, want %d", got, tt.want)
			}
		})
	}
}

func TestTreeGlyphsAlign(t *testing.T) {
	for _, row := range []string{TreeBranch, TreeEnd, TreeRail} {
		if got := ansi.StringWidth(row); got != 3 {
			t.Errorf("%q is %d cells wide, want 3 so a tree's columns line up", row, got)
		}
	}
}
