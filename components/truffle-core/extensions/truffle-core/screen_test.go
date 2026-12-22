package trufflecore

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestReportScreen_ScrollsAndCloses(t *testing.T) {
	t.Parallel()

	r := &reportScreen{title: "T", rows: make([]string, screenRows+5)}

	for range 10 {
		_, err := r.HandleInput("j")
		if err != nil {
			t.Fatal(err)
		}
	}

	out := r.Render(0)
	if r.offset != 5 || !strings.Contains(out[len(out)-1], "6-29 of 29") {
		t.Errorf("offset %d, hint %q", r.offset, out[len(out)-1])
	}

	got, err := r.HandleMouse(sdk.MouseEvent{Type: sdk.MouseClick, Button: sdk.MouseButtonLeft})
	if err != nil || !got.Done {
		t.Errorf("click = %+v, %v", got, err)
	}
}
