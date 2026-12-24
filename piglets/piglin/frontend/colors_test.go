package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

func TestRecolor_FollowsTheBackgroundAndComputesOnce(t *testing.T) {
	s, _ := testSession(t)
	s.theme = &fe.Theme{Name: darkTheme, Dark: true}
	s.recolor()

	before := s.palette[style.Surface]

	if s.backgroundReply("x") {
		t.Error("a typed letter was taken for the terminal's reply")
	}

	if !s.backgroundReply("\x1b]11;rgb:ffff/ffff/ffff\x07") {
		t.Fatal("the terminal's reply was not read")
	}

	if after := s.palette[style.Surface]; after == before {
		t.Errorf("the surface stays %s on a white background", after)
	}

	s.palette = nil
	s.recolor()

	if s.palette != nil {
		t.Error("the colours were computed again with nothing changed")
	}
}
