package shell

import "testing"

func TestCallReadsCommandsSpecially(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    string
	}{
		{"cd", "cd /tmp", "Dir /tmp"},
		{"head file", "head -n 3 a.go", "View a.go · first 3"},
		{"tail file", "tail -5 a.go", "View a.go · last 5"},
		{"find", "find . -name x", "Find . -name x"},
		{"ls without a directory", "ls -la", "List ."},
		{"tree dir", "tree src", "List src"},
		{"git", "git status -s", "Git status -s"},
		{"rg", "rg foo src", `Grep "foo" in src`},
		{"tee appends", "tee -a out.txt <<EOF\nx\nEOF", "Append out.txt (1 line)"},
		{"assignment only", "X=1", "Run X=1"},
		{"cat without files is a program", "cat", "Run cat"},
		{"sed that is not a view", "sed -i s/a/b/ f", "Run sed -i s/a/b/ f"},
		{"printf redirect", "printf hi > f", "Write f (1 line)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := lines(Parse(tt.command)); got != tt.want {
				t.Errorf("Parse(%q) = %q, want %q", tt.command, got, tt.want)
			}
		})
	}
}

func TestFilterNamesTrimmingStages(t *testing.T) {
	tests := []struct {
		pipeline string
		want     string
	}{
		{"ls | head", "List . · first 10"},
		{"ls | head -n 7", "List . · first 7"},
		{"ls | tail -n +3", "List . · last 3"},
		{"ls | sort | uniq", "List . · sorted · sorted"},
		{"ls | grep -v x", `List . · without "x"`},
		{"ls | grep x", `List . · matching "x"`},
		{"ls | wc -l", "List . · count"},
	}

	for _, tt := range tests {
		if got := lines(Parse(tt.pipeline)); got != tt.want {
			t.Errorf("Parse(%q) = %q, want %q", tt.pipeline, got, tt.want)
		}
	}
}

func TestWriteStepCountsTheContent(t *testing.T) {
	s := writeStep(KindWrite, "a.go", "x\ny")
	if s.Detail != "a.go (2 lines)" || s.Lang != "a.go" || s.Content != "x\ny" {
		t.Errorf("writeStep = %+v", s)
	}
}
