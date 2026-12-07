package codex

import (
	"testing"
)

func TestWindowsDecodeIndependently(t *testing.T) {
	cases := []struct{ name, primary, secondary, want string }{
		{"bad primary", `{"used_percent":"bad"}`, `{"used_percent":5}`, "secondary"},
		{"bad secondary", `{"used_percent":0}`, `{"used_percent":[]}`, "primary"},
		{"missing percent", `{}`, `{"used_percent":5}`, "secondary"},
		{"null percent", `{"used_percent":null}`, `{"used_percent":5}`, "secondary"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"rate_limit":{"primary_window":` + tc.primary + `,"secondary_window":` + tc.secondary + `}}`
			q, err := Parse([]byte(body), testNow())

			if err != nil || len(q.Windows) != 1 || q.Windows[0].ID != tc.want {
				t.Fatalf("windows = %v, err = %v", q, err)
			}
		})
	}
}
