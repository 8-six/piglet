package shell

import (
	"testing"
)

func TestParse_NamesTheCommandsItReadsSpecially(t *testing.T) {
	t.Parallel()

	for command, want := range map[string]Step{
		"sed -n '2,9p' a.go":          {Kind: KindView, Detail: "a.go:2-9"},
		"rg -g '*.go' needle":         {Kind: KindGrep, Detail: `"needle" in *.go`},
		"ls -la":                      {Kind: KindList, Detail: "."},
		"cat > f <<EOF\nhi\nEOF":      {Kind: KindWrite, Detail: "f (1 line)"},
		"python3 <<EOF\na\nb\nEOF":    {Kind: KindScript, Detail: "python3 (2 lines)"},
		"echo x | tee -a log >/dev/n": {Kind: KindRun},
	} {
		steps := Parse(command)
		if len(steps) == 0 || steps[0].Kind != want.Kind || want.Detail != "" && steps[0].Detail != want.Detail {
			t.Errorf("Parse(%q) = %+v, want %+v", command, steps, want)
		}
	}
}
