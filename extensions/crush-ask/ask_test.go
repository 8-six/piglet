package crushask

import (
	"slices"
	"strings"
	"testing"
)

func sample(multi ...bool) []question {
	opts := []option{{Label: "A"}, {Label: "B"}}
	out := make([]question, len(multi))

	for i, m := range multi {
		out[i] = question{Question: "Q?", Header: "H", Options: opts, MultiSelect: m}
	}

	return out
}

func press(m *model, keys ...key) {
	for _, k := range keys {
		m.update(k, "")
	}
}

func TestParse(t *testing.T) {
	option := func(label string) map[string]any { return map[string]any{"label": label} }
	question := func(header string, options ...any) map[string]any {
		return map[string]any{"question": "Q?", "header": header, "options": options}
	}

	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{"ok", map[string]any{"questions": []any{question("H", option("a"), option("b"))}}, ""},
		{"none", map[string]any{}, "1 to 4"},
		{"one option", map[string]any{"questions": []any{question("H", option("a"))}}, "options must hold"},
		{"no header", map[string]any{"questions": []any{question("", option("a"), option("b"))}}, "header"},
		{"empty label", map[string]any{"questions": []any{question("H", option(""), option("b"))}}, "label"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parse(tt.args)

			got := ""
			if err != nil {
				got = err.Error()
			}

			if (tt.want == "") != (err == nil) || !strings.Contains(got, tt.want) {
				t.Fatalf("error = %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

func TestSingleQuestion(t *testing.T) {
	m := newModel(sample(false))
	press(m, keyDown, keyEnter)

	if !m.done {
		t.Fatal("choosing on a lone question should submit")
	}

	if got := m.answers()[0].Choices; !slices.Equal(got, []string{"B"}) {
		t.Errorf("choices = %v, want [B]", got)
	}
}

func TestTabsAndReview(t *testing.T) {
	m := newModel(sample(false, false))
	press(m, keyEnter)

	if m.tab != 1 {
		t.Fatalf("tab = %d, want 1 after answering the first", m.tab)
	}

	press(m, keyEnter)

	if !m.review() || m.done {
		t.Fatalf("tab = %d done = %v, want the review tab and not done", m.tab, m.done)
	}

	press(m, keyRight)

	if m.tab != 0 {
		t.Errorf("right from review should wrap to the first tab, got %d", m.tab)
	}

	press(m, keyLeft, keyEnter)

	if !m.done {
		t.Error("enter on review should submit")
	}
}

func TestMultiSelect(t *testing.T) {
	m := newModel(sample(true))
	press(m, keySpace, keyDown, keySpace)

	if got := m.answers()[0].Choices; !slices.Equal(got, []string{"A", "B"}) {
		t.Fatalf("choices = %v, want both", got)
	}

	press(m, keySpace)

	if got := m.answers()[0].Choices; !slices.Equal(got, []string{"A"}) {
		t.Errorf("choices = %v, want space to untoggle B", got)
	}

	press(m, keyEnter)

	if !m.done {
		t.Error("enter on an answered multi-select should submit")
	}
}

func TestTypedAnswer(t *testing.T) {
	m := newModel(sample(false))
	press(m, keyUp, keyEnter)

	if !m.typing {
		t.Fatal("enter on the last row should start typing")
	}

	m.update(keyText, "hi")
	press(m, keySpace)
	m.update(keyText, "yo")
	press(m, keyBackspace, keyEnter)

	got := m.answers()[0]
	if got.Other != "hi y" || len(got.Choices) != 0 || !m.done {
		t.Errorf("answer = %+v done = %v, want other %q", got, m.done, "hi y")
	}
}

func TestEmptyTypedAnswerPicksNothing(t *testing.T) {
	m := newModel(sample(false))
	press(m, keyUp, keyEnter, keyEnter)

	if m.done || m.answered(0) || m.typing {
		t.Errorf("empty text should leave the question open: done=%v typing=%v", m.done, m.typing)
	}
}

func TestEscape(t *testing.T) {
	m := newModel(sample(false))
	press(m, keyEscape)

	if !m.cancelled {
		t.Error("escape should dismiss")
	}
}

func TestResult(t *testing.T) {
	got := result([]answer{
		{Question: "Which?", Choices: []string{"A", "B"}, Other: "C"},
		{Question: "Skipped?"},
	})

	want := "The user answered:\n- \"Which?\": A, B, C\n- \"Skipped?\": (no answer)"
	if got != want {
		t.Errorf("result = %q, want %q", got, want)
	}
}

func TestViewRows(t *testing.T) {
	qs := sample(false, true)
	qs[0].Options[0].Description = "the first"
	qs[0].Options[1].Preview = "line one\nline two"
	m := newModel(qs)

	text := strings.Join(m.view(nil, 40), "\n")
	for _, want := range []string{"Questions ╱", "○ H", "Submit", "▸ ○ A", "the first", "Type something…"} {
		if !strings.Contains(text, want) {
			t.Errorf("view lacks %q:\n%s", want, text)
		}
	}

	press(m, keyDown)

	text = strings.Join(m.view(nil, 40), "\n")
	if !strings.Contains(text, "Preview") || !strings.Contains(text, "line two") {
		t.Errorf("focusing an option with a preview should show it:\n%s", text)
	}

	press(m, keyRight, keyRight)

	if text = strings.Join(m.view(nil, 40), "\n"); !strings.Contains(text, "not answered") {
		t.Errorf("review should flag unanswered questions:\n%s", text)
	}

	for _, row := range m.view(nil, 40) {
		if n := len([]rune(row)); n > 40 {
			t.Errorf("row %q is %d wide, want at most 40", row, n)
		}
	}
}
