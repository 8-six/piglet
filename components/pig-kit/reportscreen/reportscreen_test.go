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
	if s.offset != 5 || !strings.Contains(out[len(out)-1], "6-29 of 29") {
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

func TestScreen_EmptyShowsOnlyTheCloseMarker(t *testing.T) {
	t.Parallel()

	out := New("T", nil, nil).Render(0)
	if got := out[len(out)-1]; got != "esc close" {
		t.Errorf("hint = %q", got)
	}
}
