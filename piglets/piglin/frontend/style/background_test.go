package style

import "testing"

func TestParseBackground_ReadsTheReply(t *testing.T) {
	t.Parallel()

	for reply, want := range map[string]string{
		"\x1b]11;rgb:1a1a/1b1b/2626\x1b\\":      "#1a1b26",
		"\x1b]11;rgb:ff/80/00\x07":              "#ff8000",
		"\x1b]11;rgba:0000/0000/ffff/ffff\x07":  "#0000ff",
		"\x1b]11;#1E1E2E\x07":                   "#1e1e2e",
		"\x1b]10;rgb:1a1a/1b1b/2626\x1b\\":      "",
		"\x1b]11;rgb:1a1a/1b1b\x07":             "",
		"\x1b]11;rgb:zz/00/00\x07":              "",
		"\x1b]11;rgb:1a1a/1b1b/2626\x1b\\extra": "",
		"x":                                     "",
	} {
		if got, ok := ParseBackground(reply); got != want || ok != (want != "") {
			t.Errorf("%q = %q, %t; want %q", reply, got, ok, want)
		}
	}
}

func TestIsColor(t *testing.T) {
	t.Parallel()

	if !IsColor("#00a86b") || IsColor("green") || IsColor("") {
		t.Error("a colour is six digits after a #")
	}
}
