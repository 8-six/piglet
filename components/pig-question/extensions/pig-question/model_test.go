package pigquestion

import "testing"

func two(multi bool) []question {
	q := question{Header: "H", Question: "Q?", MultiSelect: multi, Options: []option{{Label: "a"}, {Label: "b"}}}

	return []question{q, q}
}

func TestModel_AnswersAndSubmits(t *testing.T) {
	t.Parallel()

	m := newModel(two(false))
	m.update(keyEnter, "")
	m.update(keyDown, "")
	m.update(keyEnter, "")

	if !m.review() || m.done {
		t.Fatalf("tab %d, done %v", m.tab, m.done)
	}

	m.update(keyEnter, "")
	got := m.answers()

	if !m.done || got[0].Choices[0] != "a" || got[1].Choices[0] != "b" {
		t.Errorf("answers = %+v", got)
	}
}

func TestModel_TakesATypedAnswer(t *testing.T) {
	t.Parallel()

	m := newModel(two(false)[:1])
	m.update(keyUp, "")
	m.update(keyEnter, "")
	m.update(keyText, "hix")
	m.update(keyBackspace, "")
	m.update(keyEnter, "")

	if got := m.answers(); !m.done || got[0].Other != "hi" || len(got[0].Choices) != 0 {
		t.Errorf("answers = %+v", got)
	}
}

func TestModel_EscapeCancels(t *testing.T) {
	t.Parallel()

	m := newModel(two(true))
	m.update(keySpace, "")
	m.update(keyEscape, "")

	if !m.cancelled || !m.picked[0][0] {
		t.Errorf("model = %+v", m)
	}
}
