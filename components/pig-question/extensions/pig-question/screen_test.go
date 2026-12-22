package pigquestion

import "testing"

func TestKeyOf_NamesInput(t *testing.T) {
	t.Parallel()

	for data, want := range map[string]key{"\x1b[A": keyUp, "\r": keyEnter, "\x1b": keyEscape, "q": keyText} {
		if got, _ := keyOf(data); got != want {
			t.Errorf("keyOf(%q) = %d, want %d", data, got, want)
		}
	}
}

func TestScreen_HandleInputClosesOnEscape(t *testing.T) {
	t.Parallel()

	s := &screen{model: newModel(two(false))}

	got, err := s.HandleInput("\x1b")
	if err != nil || !got.Done || len(s.Render(40)) == 0 {
		t.Errorf("result = %+v, %v", got, err)
	}
}
