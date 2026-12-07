package permission

import "testing"

func TestPolicyThenPreservesOrder(t *testing.T) {
	p := Policy{Rules: []Rule{{Tool: "bash", Action: Deny}}}

	p = p.Then(Policy{Rules: []Rule{{Tool: "bash", Action: Allow}}})
	if got := p.Evaluate("bash", nil).Action; got != Allow {
		t.Fatalf("later rule = %q", got)
	}
}

func TestPolicyIntersectKeepsEveryDenial(t *testing.T) {
	allowAll := Policy{Rules: []Rule{{Tool: "*", Action: Allow}}}
	denyBash := Policy{Rules: []Rule{{Tool: "bash", Action: Deny}}}

	policies := map[string]Policy{
		"deny second": allowAll.Intersect(denyBash),
		"deny first":  denyBash.Intersect(allowAll),
	}

	for name, p := range policies {
		if got := p.Evaluate("bash", nil).Action; got != Deny {
			t.Errorf("%s: bash = %q, want deny", name, got)
		}

		if got := p.Evaluate("read", nil).Action; got != Allow {
			t.Errorf("%s: read = %q, want allow", name, got)
		}
	}
}
