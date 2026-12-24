package style

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestBar_FillsToAnEighthOfACell(t *testing.T) {
	for percent, want := range map[float64]string{
		-5: "────", 0: "────", 1: "────", 5: "▎───", 50: "██──", 60: "██▍─", 200: "████",
	} {
		if got := ansi.Strip(Bar(Palette{}, percent, 4, Accent)); got != want {
			t.Errorf("Bar(%v) = %q, want %q", percent, got, want)
		}
	}
}

func TestNumbers_AreShort(t *testing.T) {
	if Short(1500) != "1.5k" || Short(12) != "12" || Percent(50) != "50%" {
		t.Errorf("numbers = %q %q %q", Short(1500), Short(12), Percent(50))
	}
}

func TestLimit_StandsOutOnlyOnceItMatters(t *testing.T) {
	for _, tt := range []struct {
		percent   float64
		bar, text Token
	}{
		{0, Accent, TextMuted}, {70, Accent, TextMuted}, {71, Warning, Warning}, {90, Warning, Warning}, {91, Danger, Danger},
	} {
		if bar, text := LimitToken(tt.percent), LimitText(tt.percent); bar != tt.bar || text != tt.text {
			t.Errorf("%v%% = %s, %s", tt.percent, bar, text)
		}
	}
}

func TestStyle_HasEveryRawColour(t *testing.T) {
	sgr := regexp.MustCompile(`\\x1b\[[0-9;]*m`)

	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			filepath.Dir(path) == filepath.Join("..", "style") {
			return err
		}

		data, err := os.ReadFile(path) //nolint:gosec // the module's own source
		if err != nil {
			return err
		}

		if sgr.Match(data) {
			t.Errorf("%s writes a colour itself", path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
