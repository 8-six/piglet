package termtext

import "testing"

func TestPlain_DropsEveryControl(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"plain ção \u6f22 🙂":                   "plain ção \u6f22 🙂",
		"a\x1b[2Jb\x1b[5;5Hc":                  "abc",
		"\x1b[31mred\x1b[0m\r\nnext\r":         "red\nnext",
		"x\x1b]0;TITLE\x07y\x1b]52;c;QQ\x1b\\": "xy",
		"a\x1b]0;open\nb":                      "a\nb",
		"\tif\a\x7f\u009b":                     "\tif",
		"\x1bPq\x1b\\z\x1b(B\x1b7!\x1b":        "z!",
		"\x1b[12":                              "",
		"\x1b[1\x1b[2Jk":                       "k",
	} {
		if got := Plain(in); got != want {
			t.Errorf("Plain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStyled_KeepsColoursAndLinks(t *testing.T) {
	t.Parallel()

	const safe = "\x1b[1;38;2;1;2;3mx\x1b[0m \x1b]8;;https://a.b\x1b\\link\x1b]8;;\x1b\\ é"
	if got := Styled(safe); got != safe {
		t.Errorf("Styled = %q", got)
	}

	for in, want := range map[string]string{
		"\x1b[31ma\x1b[2Jb\nc\t":       "\x1b[31mabc",
		"\x1b[?25lx\x1b[>4;1my\x1b]8;": "xy",
		"\u009b2Jz":                    "2Jz",
	} {
		if got := Styled(in); got != want {
			t.Errorf("Styled(%q) = %q, want %q", in, got, want)
		}
	}
}

func BenchmarkStyled_SafeRow(b *testing.B) {
	row := "\x1b[38;2;1;2;3m│\x1b[39m some text of a card that is as wide as a usual terminal row, more or less"

	for b.Loop() {
		_ = Styled(row)
	}
}
