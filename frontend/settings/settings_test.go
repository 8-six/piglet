package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultsOnZeroValue(t *testing.T) {
	var s Settings

	if s.ToolRows() != 10 || s.ThinkingRows() != 10 || !s.SidebarAllowed() || !s.ShowGit() || !s.ShowStatuses() ||
		s.ToastLife() != 5*time.Second || s.Animation() != "shimmer" || s.Label() != "Working" {
		t.Errorf("zero value is not today's behaviour: %+v", s)
	}
}

func TestJSONFormat(t *testing.T) {
	off := false
	want := `{"toolLines":20,"thinkingLines":4,"sidebar":"never","gitMarks":false,"helpStatus":false,` +
		`"toastSeconds":2,"gitSeconds":9,"workingAnimation":"waves","workingLabel":"Busy",` +
		`"imageBlocks":false,"toolBlocks":"full","contextGrid":"compact"}`

	data, err := json.Marshal(Settings{
		ToolLines: 20, ThinkingLines: 4, Sidebar: "never", GitMarks: &off, HelpStatus: &off, ToastSeconds: 2, GitSeconds: 9,
		WorkingAnimation: "waves", WorkingLabel: "Busy", ImageBlocks: &off, ToolBlocks: "full", ContextGrid: "compact",
	})
	if err != nil || string(data) != want {
		t.Errorf("json = %s, %v; want %s", data, err, want)
	}

	empty, err := json.Marshal(Settings{})
	if err != nil || string(empty) != "{}" {
		t.Errorf("zero value writes %s, %v, want {}", empty, err)
	}
}

func TestReaderToleratesAndFollowsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	var r Reader

	write := func(text string) {
		t.Helper()

		err := os.WriteFile(path, []byte(text), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	write(`{"toolLines":25,"gitMarks":false`) // partial

	if got, _ := r.Read(path); got.ToolRows() != 10 || !got.ShowGit() {
		t.Errorf("broken file = %+v, want the defaults", got)
	}

	write(`{"toolLines":25,"gitMarks":false,"unknown":1}`)

	got, changed := r.Read(path)
	if !changed || got.ToolRows() != 25 || got.ShowGit() {
		t.Errorf("file = %+v, %v", got, changed)
	}

	if _, again := r.Read(path); again {
		t.Error("an unchanged file reported a change")
	}

	err := os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if got, changed := r.Read(path); !changed || got.ToolRows() != 10 {
		t.Errorf("removed file = %+v, %v, want the defaults and a change", got, changed)
	}
}

func TestClamps(t *testing.T) {
	s := Settings{ToolLines: 5000, ToastSeconds: -3}
	if s.ToolRows() != maxLines || s.ToastLife() != 5*time.Second {
		t.Errorf("clamps: %d rows, %v", s.ToolRows(), s.ToastLife())
	}
}

func TestReaderMissingFileIsDefaults(t *testing.T) {
	var r Reader

	if got, changed := r.Read(filepath.Join(t.TempDir(), "none.json")); changed || got.ToolRows() != 10 {
		t.Errorf("missing file = %+v, %v", got, changed)
	}
}

func TestAnimationAndLabel(t *testing.T) {
	tests := []struct {
		name          string
		set           Settings
		wantAnimation string
		wantLabel     string
	}{
		{name: "defaults", wantAnimation: "shimmer", wantLabel: "Working"},
		{
			name: "chosen", set: Settings{WorkingAnimation: "dna", WorkingLabel: " Busy "},
			wantAnimation: "dna", wantLabel: "Busy",
		},
		{
			name: "unknown preset", set: Settings{WorkingAnimation: "zzz", WorkingLabel: "  "},
			wantAnimation: "shimmer", wantLabel: "Working",
		},
		{name: "none", set: Settings{WorkingAnimation: "none"}, wantAnimation: "none", wantLabel: "Working"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.set.Animation(); got != tt.wantAnimation {
				t.Errorf("Animation() = %q, want %q", got, tt.wantAnimation)
			}

			if got := tt.set.Label(); got != tt.wantLabel {
				t.Errorf("Label() = %q, want %q", got, tt.wantLabel)
			}
		})
	}
}
