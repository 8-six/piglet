package settings

import (
	"strconv"
	"testing"
)

func spec(t *testing.T, id string) Spec {
	t.Helper()

	for _, sp := range Specs() {
		if sp.ID == id {
			return sp
		}
	}

	t.Fatalf("no setting %q", id)

	return Spec{}
}

func TestDefaultsMatchTheZeroValue(t *testing.T) {
	for _, sp := range Specs() {
		if !sp.IsDefault(Settings{}) {
			t.Errorf("%s: zero settings show %q, want default %q", sp.ID, sp.Value(Settings{}), sp.Default)
		}
	}
}

func TestApplyAndReset(t *testing.T) {
	tests := []struct {
		name  string
		id    string
		value string
		ok    bool
		check func(Settings) bool
	}{
		{"number", "toolLines", "25", true, func(s Settings) bool { return s.ToolLines == 25 }},
		{"number default clears", "toolLines", "10", true, func(s Settings) bool { return s.ToolLines == 0 }},
		{"number too big", "toolLines", "9999", false, nil},
		{"number zero", "toastSeconds", "0", false, nil},
		{"number text", "toastSeconds", "abc", false, nil},
		{"unit suffix", "toastSeconds", "7s", true, func(s Settings) bool { return s.ToastSeconds == 7 }},
		{"bool off", "gitMarks", "false", true, func(s Settings) bool { return s.GitMarks != nil && !*s.GitMarks }},
		{"bool on clears", "gitMarks", "true", true, func(s Settings) bool { return s.GitMarks == nil }},
		{"image blocks off", "imageBlocks", "false", true, func(s Settings) bool { return !s.ImageChips() }},
		{"context grid off", "contextGrid", "off", true, func(s Settings) bool { return s.Grid() == GridOff }},
		{"context grid default clears", "contextGrid", "blocks", true, func(s Settings) bool { return s.ContextGrid == "" }},
		{"context grid junk", "contextGrid", "huge", false, nil},
		{"tool blocks full", "toolBlocks", "full", true, func(s Settings) bool { return s.Blocks() == BlocksFull }},
		{"tool blocks default clears", "toolBlocks", "compact", true, func(s Settings) bool { return s.ToolBlocks == "" }},
		{"bool junk", "gitMarks", "maybe", false, nil},
		{"enum", "sidebar", "never", true, func(s Settings) bool { return s.Sidebar == "never" }},
		{"enum junk", "sidebar", "left", false, nil},
		{"contrast", "sidebarContrast", "normal", true, func(s Settings) bool { return s.Contrast() == "normal" }},
		{"usage card", "usageStyle", "card", true, func(s Settings) bool { return s.Usage() == "card" }},
		{"usage junk", "usageStyle", "wide", false, nil},
		{
			"enum default clears", "workingAnimation", "shimmer", true,
			func(s Settings) bool { return s.WorkingAnimation == "" },
		},
		{"text", "workingLabel", "Busy", true, func(s Settings) bool { return s.WorkingLabel == "Busy" }},
		{"empty text is the default", "workingLabel", "  ", true, func(s Settings) bool { return s.WorkingLabel == "" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s Settings

			err := spec(t, tt.id).Apply(&s, tt.value)
			if (err == nil) != tt.ok {
				t.Fatalf("Apply error = %v, want ok %v", err, tt.ok)
			}

			if tt.ok && !tt.check(s) {
				t.Errorf("settings after Apply = %+v", s)
			}
		})
	}
}

func TestNext(t *testing.T) {
	tests := []struct {
		name string
		id   string
		cur  Settings
		dir  int
		want string
	}{
		{"bool flips", "gitMarks", Settings{}, 1, "false"},
		{"tool blocks steps", "toolBlocks", Settings{}, 1, "full"},
		{"context grid steps", "contextGrid", Settings{}, 1, "compact"},
		{"enum wraps forward", "sidebar", Settings{Sidebar: "never"}, 1, "auto"},
		{"enum wraps back", "sidebar", Settings{}, -1, "never"},
		{"list steps up to the next value", "toolLines", Settings{ToolLines: 12}, 1, "15"},
		{"list steps down to the previous value", "toolLines", Settings{ToolLines: 12}, -1, "10"},
		{"list wraps forward", "toolLines", Settings{ToolLines: 30}, 1, "5"},
		{"list wraps back", "toolLines", Settings{ToolLines: 5}, -1, "30"},
		{"sidebar width steps by two", "sidebarWidth", Settings{SidebarWidth: 40}, 1, "42"},
		{"sidebar width clamps low", "sidebarWidth", Settings{SidebarWidth: 24}, -1, "24"},
		{"sidebar width clamps high", "sidebarWidth", Settings{SidebarWidth: 60}, 1, "60"},
		{"text stays", "workingLabel", Settings{WorkingLabel: "x"}, 1, "x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := spec(t, tt.id).Next(tt.cur, tt.dir); got != tt.want {
				t.Errorf("Next = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNextWalksEachFixedListAndWraps(t *testing.T) {
	tests := []struct {
		id    string
		steps []int
	}{
		{"toolLines", []int{5, 10, 15, 20, 30}},
		{"thinkingLines", []int{5, 10, 15, 20, 30}},
		{"toastSeconds", []int{2, 5, 10, 30}},
		{"gitSeconds", []int{1, 3, 5, 10, 30}},
	}

	for _, tt := range tests {
		tp := spec(t, tt.id)

		for i, value := range tt.steps {
			for _, dir := range []int{1, -1} {
				var cur Settings

				err := tp.Apply(&cur, strconv.Itoa(value))
				if err != nil {
					t.Fatalf("%s: Apply(%d) error: %v", tt.id, value, err)
				}

				want := strconv.Itoa(tt.steps[(i+dir+len(tt.steps))%len(tt.steps)])
				if got := tp.Next(cur, dir); got != want {
					t.Errorf("%s: Next(%d, %d) = %q, want %q", tt.id, value, dir, got, want)
				}
			}
		}
	}
}
