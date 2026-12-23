package pigquota

import (
	"testing"
)

func TestPublished_KeepsOnlyShowableQuotas(t *testing.T) {
	t.Parallel()

	var p published

	window := []any{map[string]any{"label": "5h", "used": 23.4}}

	if p.Store(map[string]any{"provider": "a"}) || p.Store(make(chan int)) || p.Store("text") {
		t.Error("an unusable payload was kept")
	}

	if !p.Store(map[string]any{"provider": "b", "windows": window}) ||
		!p.Store(map[string]any{"provider": "a", "windows": window}) ||
		!p.Store(map[string]any{"provider": "c", "credits": map[string]any{"has": true, "balance": "$5.00"}}) {
		t.Fatal("a quota was refused")
	}
}

func TestPublished_AnswersByProvider(t *testing.T) {
	t.Parallel()

	var p published

	for _, name := range []string{"b", "a"} {
		p.Store(map[string]any{"provider": name, "windows": []any{map[string]any{"label": "5h", "used": 23.4}}})
	}

	all := p.Of("")
	if len(all) != 2 || all[0].Provider != "a" || len(p.Of("c")) != 0 || len(p.Of("b")) != 1 {
		t.Errorf("all = %+v", all)
	}

	if p.Status("a") != "5h 23%" || p.Status("") != "" || p.Status("c") != "" {
		t.Errorf("status = %q", p.Status("a"))
	}

	p.Store(map[string]any{"provider": "c", "windows": nil, "credits": map[string]any{"has": true, "balance": "$4.20"}})

	if got := p.Status("c"); got != "Credits $4.20" {
		t.Errorf("status without windows = %q", got)
	}
}
