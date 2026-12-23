package reportscreen

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestScreen_ScrollsAndCloses(t *testing.T) {
	t.Parallel()

	s := New("T", nil, make([]string, pageRows+5))

	for range 10 {
		_, err := s.HandleInput("j")
		if err != nil {
			t.Fatal(err)
		}
	}

	out := s.Render(0)
	if s.offset != 5 || !strings.Contains(out[len(out)-1], "6-21 of 21") {
		t.Errorf("offset %d, hint %q", s.offset, out[len(out)-1])
	}

	for _, key := range []string{"k", " ", "q"} {
		_, err := s.HandleInput(key)
		if err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.HandleMouse(sdk.MouseEvent{Type: sdk.MouseClick, Button: sdk.MouseButtonLeft})
	if err != nil || !got.Done {
		t.Errorf("click = %+v, %v", got, err)
	}
}

func TestHandleInput_Closes(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"\x1b", "\x03", "\r", "q"} {
		got, err := New("T", nil, nil).HandleInput(key)
		if err != nil || !got.Done {
			t.Errorf("%q = %+v, %v", key, got, err)
		}
	}
}

func TestScreen_EmptyShowsOnlyTheCloseMarker(t *testing.T) {
	t.Parallel()

	out := New("T", nil, nil).Render(0)
	if got := out[len(out)-1]; got != " esc close " {
		t.Errorf("hint = %q", got)
	}
}

func TestFields_AlignsAndWrapsTheValues(t *testing.T) {
	t.Parallel()

	got := Fields(nil, "Status: on\nA longer label: "+strings.Repeat("word ", 14)+"\nplain\n", Width)
	want := "Status          on\nA longer label  " + strings.TrimSpace(strings.Repeat("word ", 10)) +
		"\n                " + strings.TrimSpace(strings.Repeat("word ", 4)) + "\nplain"

	if strings.Join(got, "\n") != want {
		t.Errorf("fields =\n%s\nwant\n%s", strings.Join(got, "\n"), want)
	}
}

func TestScreen_LaysFieldsOutForTheWidth(t *testing.T) {
	t.Parallel()

	s := New("T", nil, nil)
	s.fields = "Status: on, one request so far"

	for width, want := range map[int]string{
		33: " Status  on, one request so |         far ", 22: " Status   |   on, one request |   so far ",
	} {
		if got := strings.Join(s.Render(width), "|"); !strings.Contains(got, want) {
			t.Errorf("width %d: rows = %q", width, got)
		}
	}
}

func TestScreen_DropsTheScrollKeysWhenNarrow(t *testing.T) {
	t.Parallel()

	s := New("T", nil, make([]string, pageRows+5))

	for width, want := range map[int]string{28: " 1-16 of 21 · esc close ", 60: " 1-16 of 21 · ↑/↓ scroll · esc close "} {
		out := s.Render(width)
		if got := out[len(out)-1]; got != want {
			t.Errorf("width %d: hint = %q, want %q", width, got, want)
		}
	}
}
