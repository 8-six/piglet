package frontend

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestCopyText_WritesTheTerminalSequence(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")

	var out strings.Builder

	copyText(&out, "hi")

	if want := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("hi")) + "\x07"; out.String() != want {
		t.Errorf("wrote %q", out.String())
	}

	if name, _ := clipboardHelper(); name != "" {
		t.Errorf("helper = %q without a display", name)
	}
}
