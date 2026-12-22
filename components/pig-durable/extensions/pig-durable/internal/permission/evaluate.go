package permission

import (
	"os"
)

// Decision is the outcome of Evaluate.
type Decision struct {
	Action Action

	// Rule is the rule that decided; nil when none matched and the call is allowed.
	Rule *Rule

	// Subject is the whole command line or path of the call.
	Subject string

	// Asked are the subjects that need approval: the parts of a command line, or the path.
	Asked []string
}

// Evaluate returns the most restrictive action over the call's subjects. No match allows. A relative path is resolved
// against cwd, "" for the process's own.
func (p Policy) Evaluate(cwd, tool string, input map[string]any) Decision {
	c := newCall(cwd, tool, input)
	worst := Decision{Action: Allow, Subject: c.line}

	var (
		specific bool // a rule with a pattern allowed a part
		asked    []string
	)

	for _, s := range c.subjects {
		d := p.decideAll(c, s)
		if d.Action == Allow && d.Rule != nil && d.Rule.Pattern != "" && d.Rule.Pattern != "*" {
			specific = true
		}

		worst, asked = worst.merge(asked, d, s.text)
	}

	for _, target := range c.writes {
		d := p.Evaluate(cwd, "write", map[string]any{"path": target})
		// A rule that allows "git log *" says nothing about where the output goes.
		if d.Action == Allow && specific && target != os.DevNull {
			d.Action, d.Rule = Ask, nil
		}

		worst, asked = worst.merge(asked, d, "> "+target)
	}

	if worst.Action == Ask {
		worst.Asked = asked
	}

	return worst
}

// merge returns the stricter of the two decisions and the subjects asked so far.
func (d Decision) merge(asked []string, other Decision, subject string) (Decision, []string) {
	if other.Action == Ask {
		asked = append(asked, subject)
	}

	if moreRestrictive(other, d) {
		other.Subject = d.Subject

		return other, asked
	}

	return d, asked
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

// Grants are what "Allow for this session" remembers: each subject that was asked, so a longer line that repeats one of
// them still asks for the rest.
func Grants(tool string, d Decision) []string {
	subjects := d.Asked
	if len(subjects) == 0 {
		subjects = []string{d.Subject}
	}

	out := make([]string, len(subjects))
	for i, s := range subjects {
		out[i] = tool + "\x00" + s
	}

	return out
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

// decideAll applies the policy and its parents to one subject.
func (p Policy) decideAll(c call, s subject) Decision {
	worst := p.decide(c, s)

	for _, parent := range p.Parents {
		if d := parent.decideAll(c, s); moreRestrictive(d, worst) {
			worst = d
		}
	}

	return worst
}

func (p Policy) decide(c call, s subject) Decision {
	d := Decision{Action: Allow}

	for i := range p.Rules {
		r := &p.Rules[i]
		if !matchesTool(r.Tool, c.tool, c.input) {
			continue
		}

		if r.Pattern != "" && (c.kind == KindNone || !s.matches(r.Pattern, c.kind)) {
			continue
		}

		d.Action, d.Rule = r.Action, r
	}

	return d
}
