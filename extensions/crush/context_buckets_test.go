package crush

import (
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestBuildContextCompaction(t *testing.T) {
	branch := []sdk.BranchEntry{
		{ID: "a", Type: "message", Role: roleUser, Content: strings.Repeat("old", 100)},
		{ID: "b", Type: "message", Role: roleUser, Content: "kept"},
		{ID: "c", Type: "compaction", FirstKeptEntryID: "b", Content: "summary text"},
		{ID: "d", Type: "message", Role: roleUser, Content: "new"},
	}

	r := sampleReport()
	r.Known = false

	f := buildContext(r, branch)

	if c := category(f, catCompacted); c == nil || c.Preview[0].Excerpt != "summary text" {
		t.Errorf("compacted = %+v", c)
	}

	user := category(f, catUser)
	if user == nil || len(user.Preview) != 2 {
		t.Errorf("user previews = %+v, want the kept and the new message only", user)
	}
}

func TestPreviewIsCapped(t *testing.T) {
	branch := make([]sdk.BranchEntry, 0, 20)
	for range 20 {
		branch = append(branch, sdk.BranchEntry{Role: roleUser, Content: strings.Repeat("é", 1_000)})
	}

	user := category(buildContext(sampleReport(), branch), catUser)
	if len(user.Preview) != previewItems {
		t.Fatalf("previews = %d, want %d", len(user.Preview), previewItems)
	}

	if n := len([]rune(user.Preview[0].Excerpt)); n > previewChars/2+1 {
		t.Errorf("excerpt has %d characters", n)
	}
}

func TestExcerptCutsOnACharacterBoundary(t *testing.T) {
	short := "  short  "
	if got := excerpt(short); got != "short" {
		t.Errorf("excerpt = %q", got)
	}

	long := strings.Repeat("é", previewChars)

	got := excerpt(long)
	if !strings.HasSuffix(got, "…") || strings.ContainsRune(strings.TrimSuffix(got, "…"), '\uFFFD') {
		t.Errorf("excerpt broke a character: %q", got)
	}
}

func TestBucketGroupsAddUpAndChildrenAreLargestFirst(t *testing.T) {
	var b bucket

	b.add("a", "text", 10)
	b.group("read", 4)
	b.group("bash", 9)
	b.group("read", 6)

	cat := b.category("output", 1)

	if cat.Tokens != 10 || len(cat.Children) != 2 || cat.Children[0] != (contextChild{"read", 10}) ||
		cat.Children[1] != (contextChild{"bash", 9}) {
		t.Errorf("category = %+v", cat)
	}

	scaled := b.category("output", 0.5)
	if scaled.Tokens != 5 {
		t.Errorf("scaled tokens = %d, want 5", scaled.Tokens)
	}
}

func TestPromptBucketsSplitBuiltinFromCustomTools(t *testing.T) {
	buckets := map[string]*bucket{catSystem: {}, catInstructions: {}, catSkills: {}, catBuiltin: {}, catCustom: {}}

	promptBuckets(buckets, prompt{tools: []tool{
		{Name: "read", Source: "builtin", Tokens: 3, Active: true},
		{Name: "off", Tokens: 100},
		{Name: "mcp__a__b", Tokens: 5, Active: true, MCP: true},
		{Name: "ext", Source: "pig-lsp", Tokens: 7, Active: true},
	}})

	if buckets[catBuiltin].tokens() != 3 || buckets[catCustom].tokens() != 12 {
		t.Errorf("builtin %d, custom %d; want 3 and 12 (inactive tools are not counted)",
			buckets[catBuiltin].tokens(), buckets[catCustom].tokens())
	}
}

func TestKeptWithoutACompactionIsTheWholeBranch(t *testing.T) {
	branch := []sdk.BranchEntry{{ID: "a"}, {ID: "b"}}

	live, summary := kept(branch)
	if len(live) != 2 || summary != "" {
		t.Errorf("kept = %v, %q", live, summary)
	}
}
