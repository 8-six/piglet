package glob

import "testing"

func TestMatch_PathsKeepSlashesAndDotFiles(t *testing.T) {
	checkGlobs(t, Path, []globCase{
		{"*.go", "a.go", true},
		{"*.go", "d/a.go", false},
		{"**/*.go", "d/e/a.go", true},
		{"**/*.go", "a.go", true},
		{"d/**", "d/e/f", true},
		{"*", ".env", false},
		{".*", ".env", true},
		{"**/x", ".git/x", false},
		{"a?c", "abc", true},
		{"a?c", "a/c", false},
		{"[a-c]x", "bx", true},
		{"[!a-c]x", "bx", false},
	})
}

func TestMatch_CommandModeCrossesSlashes(t *testing.T) {
	checkGlobs(t, Command, []globCase{
		{"rm *", "rm -rf /tmp/x", true},
		{"rm *", "ls", false},
		{"cat *", "cat .env", true},
		{"git ?", "git x", true},
	})
}

func TestMatch_NoCase(t *testing.T) {
	checkGlobs(t, Options{NoCase: true}, []globCase{{"Read", "read", true}, {"[A-Z]", "q", true}})
}
