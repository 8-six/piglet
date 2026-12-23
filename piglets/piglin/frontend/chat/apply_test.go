package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func ids(c *Chat) string {
	out := make([]string, len(c.entries))
	for i, e := range c.entries {
		out[i] = e.id
	}

	return strings.Join(out, "")
}

func TestApply_InsertUpdateAndRemove(t *testing.T) {
	var c Chat

	for _, step := range []struct {
		op   fe.Op
		want string
	}{
		{fe.Op{Kind: fe.Insert, ID: "a"}, "a"},
		{fe.Op{Kind: fe.Insert, ID: "b", Index: 9}, "ab"},
		{fe.Op{Kind: fe.Insert, ID: "b", Index: -1}, "ba"},
		{fe.Op{Kind: fe.Update, ID: "a"}, "ba"},
		{fe.Op{Kind: fe.Update, ID: "c", Index: 1}, "bca"},
		{fe.Op{Kind: fe.Remove, ID: "c"}, "ba"},
		{fe.Op{Kind: fe.Remove, ID: "x"}, "ba"},
	} {
		c.Apply(step.op)

		if got := ids(&c); got != step.want {
			t.Errorf("%+v: %q, want %q", step.op, got, step.want)
		}
	}
}

func TestSetters_DropOnlyWhatChanged(t *testing.T) {
	c := Chat{entries: []entry{{id: "a", node: fe.ToolCard{Status: fe.ToolRunning}, lines: []string{"x"}}}}

	for name, set := range map[string]func(){
		"limits":  func() { c.SetLimits(3, 4) },
		"look":    func() { c.SetLook(Look{Full: true}) },
		"idle":    func() { c.SetIdle(true) },
		"spinner": func() { c.SetSpinner("*") },
		"waiting": func() { c.SetWaiting(toolAsk) },
		"hover":   func() { c.SetHover("a") },
	} {
		c.entries[0].lines = []string{"x"}

		set()

		if c.entries[0].lines != nil {
			t.Errorf("%s kept the rendering", name)
		}
	}

	if c.SetHover("a") || limit(0) != collapsedLines || limit(2) != 2 {
		t.Error("an unchanged value changed something")
	}
}

func TestStarted_IgnoresStartupLinesAndToasts(t *testing.T) {
	c := Chat{}
	c.Apply(fe.Op{Kind: fe.Insert, ID: "logo", Node: fe.Lines{Lines: []string{"logo"}}})
	c.FinishStartup()
	c.Apply(fe.Op{Kind: fe.Insert, ID: "t", Index: 1, Node: fe.Toast{Text: "hi"}})

	if c.Started() {
		t.Fatal("the banner started the chat")
	}

	c.Apply(fe.Op{Kind: fe.Insert, ID: "f", Index: 2, Node: fe.Footer{Model: "m"}})

	if f, ok := c.Footer(); !ok || f.Model != "m" || !c.Started() {
		t.Errorf("footer = %+v, %v", f, ok)
	}
}

func TestStarted_CountsOnlyPiGsErrorsAmongTheNotices(t *testing.T) {
	for name, tt := range map[string]struct {
		toast fe.Toast
		want  bool
	}{
		"a message PiG could not send": {fe.Toast{Source: HostSource, Level: fe.ToastError, Text: "no key"}, true},
		"a warning of PiG":             {fe.Toast{Source: HostSource, Level: fe.ToastWarning, Text: "tmux"}, false},
		"an extension's error":         {fe.Toast{Source: "x", Level: fe.ToastError, Text: "bad"}, false},
	} {
		c := &Chat{}
		c.FinishStartup()
		c.Apply(fe.Op{Kind: fe.Insert, ID: "n", Node: tt.toast})

		if c.Started() != tt.want {
			t.Errorf("%s: started = %v", name, c.Started())
		}
	}
}

func TestSetNoModel_SaysHowToGetOne(t *testing.T) {
	c := &Chat{}
	c.SetNoModel(true)

	if text := strings.Join(c.mixWelcome(60), "\n"); !strings.Contains(text, "/provider login") {
		t.Errorf("welcome = %q", text)
	}
}
