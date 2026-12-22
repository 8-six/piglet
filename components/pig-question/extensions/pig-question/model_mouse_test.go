package pigquestion

import "testing"

func TestModel_ClickChoosesTheOptionUnderIt(t *testing.T) {
	t.Parallel()

	m := newModel(two(false)[:1])
	m.view(nil, 60)

	for row, h := range m.hits {
		if h.option != 1 {
			continue
		}

		m.press(row, 3)

		if m.cursor[0] != 1 || m.done {
			t.Fatalf("press: cursor %d", m.cursor[0])
		}

		m.click(row, 3)

		if !m.done || !m.picked[0][1] {
			t.Fatalf("click: %+v", m.picked)
		}

		return
	}

	t.Fatal("the second option draws no row")
}

func TestModel_WheelMovesTheFocus(t *testing.T) {
	t.Parallel()

	m := newModel(two(false)[:1])
	m.wheel(1)
	m.wheel(1)
	m.wheel(-1)

	if m.cursor[0] != 1 {
		t.Errorf("cursor = %d", m.cursor[0])
	}
}
