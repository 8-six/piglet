package permission

import (
	"slices"
	"testing"
)

func bashRules(rules ...Rule) Policy {
	return Policy{Rules: append([]Rule{{Tool: toolBash, Pattern: "*", Action: Ask}}, rules...)}
}

func allow(pattern string) Rule { return Rule{Tool: toolBash, Pattern: pattern, Action: Allow} }

func TestEvaluate_GrantCoversOnlyWhatWasAsked(t *testing.T) {
	p := bashRules()
	first := p.Evaluate("", toolBash, shellInput("echo one"))
	longer := p.Evaluate("", toolBash, shellInput("echo one && touch PWNED"))

	granted := Grants(toolBash, first)
	covered := !slices.ContainsFunc(Grants(toolBash, longer), func(g string) bool { return !slices.Contains(granted, g) })

	if covered {
		t.Fatalf("grant of %v covers %v", first.Asked, longer.Asked)
	}

	if longer.Subject != "echo one && touch PWNED" {
		t.Fatalf("Subject = %q; want the whole line", longer.Subject)
	}
}

func TestEvaluate_RedirectsAreNotCoveredBySpecificAllow(t *testing.T) {
	p := bashRules(allow("git log *"), allow("echo *"))

	for _, line := range []string{
		"git log > out", "git log --oneline >> out", "echo hi > ~/.bashrc", "echo hi &> out", "echo hi >& out",
		`bash -c "echo hi > out"`,
	} {
		if d := p.Evaluate("", toolBash, shellInput(line)); d.Action == Allow {
			t.Errorf("%q is allowed", line)
		}
	}

	for _, line := range []string{"git log > /dev/null", "echo hi 2>&1", "echo hi >&2", "git log < in"} {
		if d := p.Evaluate("", toolBash, shellInput(line)); d.Action == Deny || line != "git log < in" && d.Action != Allow {
			t.Errorf("%q = %s", line, d.Action)
		}
	}

	blanket := Policy{Rules: []Rule{{Tool: toolBash, Action: Allow}}}
	if d := blanket.Evaluate("", toolBash, shellInput("echo hi > out")); d.Action != Allow {
		t.Errorf("a blanket allow asks: %+v", d)
	}

	deny := Policy{Rules: []Rule{{Tool: toolWrite, Pattern: "/etc/**", Action: Deny}}}
	if d := deny.Evaluate("/w", toolBash, shellInput("echo x > /etc/passwd")); d.Action != Deny {
		t.Errorf("a write deny does not cover a redirect: %+v", d)
	}
}

func TestEvaluate_PathSpellings(t *testing.T) {
	t.Setenv("HOME", "/home/u")

	p := Policy{Rules: []Rule{
		{Tool: toolRead, Pattern: "~/.ssh/**", Action: Deny},
		{Tool: toolRead, Pattern: "**/.env", Action: Deny},
	}}

	for _, path := range []string{
		"/home/u/.ssh/id_rsa", "~/.ssh/id_rsa", "../.ssh/id_rsa", "/home/u/proj/../.ssh/id_rsa",
		"/home/u//.ssh/id_rsa", "$HOME/.ssh/id_rsa", "./.env", ".env", "sub/../.env",
	} {
		if d := p.Evaluate("/home/u/proj", toolRead, pathInput(path)); d.Action != Deny {
			t.Errorf("%q = %s", path, d.Action)
		}
	}

	src := Policy{Rules: []Rule{{Tool: toolRead, Action: Deny}, {Tool: toolRead, Pattern: "./src/**", Action: Allow}}}
	if d := src.Evaluate("/w", toolRead, pathInput("src/a.go")); d.Action != Allow {
		t.Errorf("src/a.go = %s", d.Action)
	}

	if d := src.Evaluate("/w", toolRead, pathInput("src/../../etc/passwd")); d.Action != Deny {
		t.Errorf("an escape from src = %s", d.Action)
	}
}
