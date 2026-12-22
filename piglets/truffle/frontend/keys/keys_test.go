package keys

import "testing"

func TestParse_DecodesEachEncoding(t *testing.T) {
	for input, want := range map[string]Key{
		"a":             {Name: Text, Text: "a"},
		"olá":           {Name: Text, Text: "olá"},
		"\r":            {Name: Enter},
		"\t":            {Name: Tab},
		"\x7f":          {Name: Backspace},
		"\n":            {Name: Text, Text: "j", Ctrl: true},
		"\x10":          {Name: Text, Text: "p", Ctrl: true},
		"\x1b":          {Name: Escape},
		"\x1bb":         {Name: Text, Text: "b", Alt: true},
		"\x1b[A":        {Name: Up},
		"\x1bOH":        {Name: Home},
		"\x1b[1;5C":     {Name: Right, Ctrl: true},
		"\x1b[5~":       {Name: PageUp},
		"\x1b[3~":       {Name: Delete},
		"\x1b[Z":        {Name: Tab, Shift: true},
		"\x1b[27;5;44~": {Name: Text, Text: ",", Ctrl: true},
		"\x1b[97;5u":    {Name: Text, Text: "a", Ctrl: true},
		"\x1b[97;5:3u":  {Name: Text, Text: "a", Ctrl: true, Release: true},
		"\x1b[47:63;2u": {Name: Text, Text: "?", Shift: true},
		"\x1b[97;65u":   {Name: Text, Text: "A"},
		"\x1b[57400u":   {Name: Text, Text: "1"},
		"\x1b[57414u":   {Name: Enter},
		"\x1b[57417u":   {Name: Left},
	} {
		got, ok := Parse(input)
		if !ok || got != want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", input, got, ok, want)
		}
	}
}

func TestParse_RejectsWhatIsNotAKey(t *testing.T) {
	for _, input := range []string{
		"", "\x1b[?1u", "\x1b]11;x", "\x1bPq", "\x1b[200~", "\x1b[<0;1;1M", "\x1b[9~", "\x1b[q", "a\nb", "\x1c",
		"\x1b[1;xA", "\x1b[xu", "\x1b[57344u", "\x1bOAB",
	} {
		if got, ok := Parse(input); ok {
			t.Errorf("Parse(%q) = %+v", input, got)
		}
	}
}

func TestKey_CharNeedsCtrlAlone(t *testing.T) {
	ctrl := Key{Name: Text, Text: "p", Ctrl: true}
	if !ctrl.Char("p") || ctrl.Plain() || ctrl.Char("q") {
		t.Errorf("ctrl+p = %+v", ctrl)
	}
}
