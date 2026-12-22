package permission

import "testing"

func TestPolicy_EvaluateLastMatchingRuleWins(t *testing.T) {
	p := Policy{Rules: []Rule{{Tool: "read", Action: Deny}, {Tool: "read", Action: Ask}}}

	d := p.Evaluate("", "read", nil)
	if d.Action != Ask || d.Rule == nil || d.Rule.Action != Ask {
		t.Errorf("decision = %+v", d)
	}

	if got := p.Evaluate("", "write", nil); got.Action != Allow || got.Rule != nil {
		t.Errorf("unmatched = %+v", got)
	}
}

func TestPolicy_ThenAppendsAndIntersectKeepsTheStrictest(t *testing.T) {
	allow := Policy{Rules: []Rule{{Tool: "read", Action: Allow}}}
	deny := Policy{Rules: []Rule{{Tool: "read", Action: Deny}}}

	if got := deny.Then(allow).Evaluate("", "read", nil).Action; got != Allow {
		t.Errorf("Then = %s", got)
	}

	if got := deny.Intersect(allow).Evaluate("", "read", nil).Action; got != Deny {
		t.Errorf("Intersect = %s", got)
	}

	if got := Grants("read", Decision{Subject: "s"}); len(got) != 1 || got[0] != "read\x00s" {
		t.Error("grant key changed")
	}
}
