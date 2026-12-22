package permission

import (
	"strings"
)

// Decision is the outcome of Evaluate.
type Decision struct {
	Action Action

	// Rule is the rule that decided; nil when none matched and the call is allowed.
	Rule *Rule

	// Subject is the command or path that was matched, if any.
	Subject string
}

// Evaluate returns the most restrictive action for the call across its subjects and parents. With no match the call
// is allowed.
func (p Policy) Evaluate(tool string, input map[string]any) Decision {
	subjects, kind := callSubjects(tool, input)
	worst := Decision{Action: Allow, Subject: strings.Join(subjects, " ; ")}

	for _, subject := range subjects {
		d := p.decide(tool, input, subject, kind)
		if moreRestrictive(d, worst) {
			worst = d
		}
	}

	for _, parent := range p.Parents {
		d := parent.Evaluate(tool, input)
		if moreRestrictive(d, worst) {
			worst = d
		}
	}

	return worst
}

func moreRestrictive(d, worst Decision) bool {
	if d.Action.rank() != worst.Action.rank() {
		return d.Action.rank() > worst.Action.rank()
	}

	return worst.Rule == nil && d.Rule != nil
}

// Then returns a policy with other's rules after p's, so they take precedence.
func (p Policy) Then(other Policy) Policy {
	rules := make([]Rule, 0, len(p.Rules)+len(other.Rules))
	rules = append(rules, p.Rules...)
	rules = append(rules, other.Rules...)

	return Policy{Rules: rules}
}

// Grant is what a session remembers after "Allow for this session": the tool and the subject that asked, so a later
// call with the same tool and subject is allowed without asking. It is empty when nothing was matched, though an ask
// always comes from a rule.
func Grant(tool string, d Decision) string {
	return tool + "\x00" + d.Subject
}

// Rule is one entry. Tool is a glob over tool names; Pattern, when set, a glob over the call's subject.
type Rule struct {
	// Tool is a tool name glob.
	Tool string `json:"tool"`
	// Pattern is a glob over the call's subject (command or path); empty matches any.
	Pattern string `json:"pattern,omitempty"`
	Action  Action `json:"action"`
	// Reason is the message a deny gives the model.
	Reason string `json:"reason,omitempty"`
	// Source names where the rule came from, for messages.
	Source string `json:"source,omitempty"`
}

// Policy is an ordered rule list; later rules override earlier ones. The empty policy allows everything.
type Policy struct {
	// Rules are evaluated in order; the last match wins.
	Rules   []Rule   `json:"rules"`
	Parents []Policy `json:"parents,omitempty"`
}

// Intersect restricts a policy by another policy, without allowing later rules to override either.
func (p Policy) Intersect(other Policy) Policy {
	return Policy{Parents: []Policy{p, other}}
}

func (p Policy) decide(tool string, input map[string]any, subject string, kind Kind) Decision {
	d := Decision{Action: Allow, Subject: subject}

	for i := range p.Rules {
		r := &p.Rules[i]
		if !matchesTool(r.Tool, tool, input) {
			continue
		}

		if r.Pattern != "" && (kind == KindNone || !matchSubject(r.Pattern, subject, kind)) {
			continue
		}

		d.Action, d.Rule = r.Action, r
	}

	return d
}
