package frontend

import (
	"bytes"
	"testing"
)

func TestCopyTextWritesOSC52(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")

	var out bytes.Buffer
	copyText(&out, "hi")

	if got := out.String(); got != "\x1b]52;c;aGk=\x07" {
		t.Errorf("OSC 52 = %q", got)
	}
}

func TestNoClipboardHelperWithoutADisplay(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")

	if name, _ := clipboardHelper(); name != "" {
		t.Errorf("clipboardHelper = %q with no display", name)
	}
}
