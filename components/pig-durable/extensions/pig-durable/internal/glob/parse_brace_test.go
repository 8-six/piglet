package glob

import "testing"

func TestCompile_Braces(t *testing.T) {
	checkGlobs(t, Path, []globCase{
		{"a.{go,md}", "a.md", true},
		{"a.{go,md}", "a.js", false},
		{"f{1..3}", "f2", true},
		{"f{1..3}", "f4", false},
		{"f{3..1}", "f2", true},
		{"f{0..10..5}", "f5", true},
		{"f{0..10..5}", "f3", false},
		{"{a..c}", "b", true},
		{"{a}", "{a}", true},
		{"{a", "{a", true},
		{"f{1..x}", "f{1..x}", true},
		{"f{1..2..0}", "f1", false},
	})
}

func TestWalk_RefusesHugeRanges(t *testing.T) {
	if _, ok := walk(0, maxRangeValues+1, 1, func(int) string { return "" }); ok {
		t.Error("a huge range was expanded")
	}
}
