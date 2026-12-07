package style

import "testing"

func TestScrollbarThumb(t *testing.T) {
	cases := []struct{ total, view, track int }{{40, 10, 10}, {200, 12, 12}, {13, 12, 12}, {1000, 5, 5}, {40, 10, 8}}

	for _, tt := range cases {
		last := -1

		for offset := 0; offset <= tt.total-tt.view; offset++ {
			bar := Scrollbar{Total: tt.total, View: tt.view, Offset: offset, Track: tt.track}
			start, size := bar.Thumb()

			if size < 1 || start < 0 || start+size > tt.track || start < last {
				t.Fatalf("%+v offset %d: thumb (%d, %d) after %d is outside the track or moved up", tt, offset, start, size, last)
			}

			last = start

			if cells := bar.Cells(Palette{}, false); len(cells) != tt.track {
				t.Fatalf("%+v: %d cells, want %d", tt, len(cells), tt.track)
			}
		}

		bottom := Scrollbar{Total: tt.total, View: tt.view, Offset: tt.total - tt.view, Track: tt.track}
		if start, size := bottom.Thumb(); start+size != tt.track {
			t.Errorf("%+v: last offset leaves the thumb at (%d, %d), not at the bottom", tt, start, size)
		}
	}

	if (Scrollbar{Total: 5, View: 10}).Visible() {
		t.Error("a bar shows although everything fits")
	}
}

func TestScrollbarVisibleOnlyWhenContentOverflows(t *testing.T) {
	tests := []struct {
		name string
		bar  Scrollbar
		want bool
	}{
		{"fits", Scrollbar{Total: 10, View: 10}, false},
		{"overflows", Scrollbar{Total: 11, View: 10}, true},
		{"no window", Scrollbar{Total: 11}, false},
		{"overflows with a track of its own", Scrollbar{Total: 30, View: 10, Track: 4}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.bar.Visible(); got != tt.want {
				t.Errorf("Visible = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScrollbarCellsAtRestAndActive(t *testing.T) {
	bar := Scrollbar{Total: 40, View: 10, Offset: 0}
	rest := bar.Cells(Palette{}, false)
	active := bar.Cells(Palette{}, true)

	if len(rest) != 10 || len(active) != 10 {
		t.Fatalf("cells = %d and %d, want 10", len(rest), len(active))
	}

	start, size := bar.Thumb()
	if start != 0 || size != 2 {
		t.Fatalf("thumb = (%d, %d), want (0, 2)", start, size)
	}

	if want := "\x1b[2m" + ScrollbarThumb + "\x1b[22m"; rest[0] != want || rest[1] != want {
		t.Errorf("resting thumb = %q %q, want %q", rest[0], rest[1], want)
	}

	if rest[2] != " " {
		t.Errorf("resting track = %q, want blank", rest[2])
	}

	if want := "\x1b[2m" + ScrollbarTrack + "\x1b[22m"; active[2] != want {
		t.Errorf("active track = %q, want %q", active[2], want)
	}
}

func TestScrollbarCellsBlendTowardTheSubtleText(t *testing.T) {
	p := Palette{BgBase: "#000000", FgSubtle: "#646464"}
	cells := Scrollbar{Total: 40, View: 10}.Cells(p, true)

	if want := "\x1b[38;2;62;62;62m" + ScrollbarThumb + "\x1b[39m"; cells[0] != want {
		t.Errorf("active thumb = %q, want %q", cells[0], want)
	}

	if want := "\x1b[38;2;14;14;14m" + ScrollbarTrack + "\x1b[39m"; cells[9] != want {
		t.Errorf("active track = %q, want %q", cells[9], want)
	}
}

func TestScrollbarCellsNilWhenNothingOverflows(t *testing.T) {
	if cells := (Scrollbar{Total: 5, View: 10}).Cells(Palette{}, true); cells != nil {
		t.Errorf("cells = %q, want nil", cells)
	}
}

func TestScrollbarAppendPadsToTheColumn(t *testing.T) {
	got := Scrollbar{}.Append("ab", 5, "|")

	if want := "ab   \x1b[0m|"; got != want {
		t.Errorf("Append = %q, want %q", got, want)
	}

	if got := (Scrollbar{}).Append("abcdef", 3, "|"); got != "abcdef\x1b[0m|" {
		t.Errorf("an overlong row was cut: %q", got)
	}
}
