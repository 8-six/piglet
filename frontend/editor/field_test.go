package editor

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/keys"
)

const imageFile = "/tmp/pi-clipboard-12345678-1234-1234-1234-123456789012.png"

func press(f *Field, name keys.Name, mods ...func(*keys.Key)) {
	k := keys.Key{Name: name}
	for _, mod := range mods {
		mod(&k)
	}

	f.Press(k)
}

func shift(k *keys.Key) { k.Shift = true }

func ctrl(k *keys.Key) { k.Ctrl = true }

func TestField_SelectsAndReplaces(t *testing.T) {
	f := NewField("one two")
	press(&f, keys.Left, ctrl, shift)

	if f.Selected() != "two" || !f.HasSelection() {
		t.Fatalf("selected = %q", f.Selected())
	}

	f.Insert("😀")

	if f.String() != "one 😀" || f.CursorUnits() != 6 || f.AnchorUnits() != 6 {
		t.Errorf("text = %q, cursor %d", f.String(), f.CursorUnits())
	}
}

func TestField_LineCommandsStayOnTheLine(t *testing.T) {
	f := FieldAt("ab\ncdef", 6, 6)

	press(&f, keys.Up)

	if f.Cursor != 2 {
		t.Errorf("up = %d", f.Cursor)
	}

	press(&f, keys.Down)
	press(&f, keys.Home)
	f.Press(keys.Key{Name: keys.Text, Text: "k", Ctrl: true})

	if f.String() != "ab\n" {
		t.Errorf("ctrl+k left %q", f.String())
	}

	press(&f, keys.Backspace)
	f.Press(keys.Key{Name: keys.Text, Text: "a", Ctrl: true})
	press(&f, keys.Delete)

	if f.String() != "b" {
		t.Errorf("text = %q", f.String())
	}
}

func TestField_LeavesWhatIsNotItsOwn(t *testing.T) {
	f := NewField("x")

	for _, k := range []keys.Key{
		{Name: keys.Up},
		{Name: keys.Enter},
		{Name: keys.Text, Text: "q", Ctrl: true},
		{Name: keys.Text, Text: "a", Release: true},
		{Name: keys.Text, Text: "a", Ctrl: true, Alt: true},
	} {
		if f.Press(k) {
			t.Errorf("%+v was taken", k)
		}
	}

	if f.String() != "x" {
		t.Errorf("text = %q", f.String())
	}
}

func TestField_AnImageBlockMovesAndDeletesWhole(t *testing.T) {
	f := NewField("a " + imageFile)
	f.Blocks = true

	press(&f, keys.Left)

	if f.Cursor != 2 {
		t.Errorf("left = %d", f.Cursor)
	}

	press(&f, keys.Delete)

	if f.String() != "a " {
		t.Errorf("text = %q", f.String())
	}
}

func TestField_EditIsTheSmallestChange(t *testing.T) {
	f := NewField("abXc")

	got, changed := f.Edit("abc")
	if !changed || got != (fe.Edit{From: 2, To: 2, Text: "X", Cursor: 4, Len: 3}) {
		t.Errorf("edit = %+v, %v", got, changed)
	}

	if _, changed = f.Edit("abXc"); changed {
		t.Error("the same text changed")
	}
}
