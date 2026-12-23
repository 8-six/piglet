package piglincore

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExcerpt_CutsOnACharacter(t *testing.T) {
	t.Parallel()

	got := excerpt(strings.Repeat("é", previewChars))
	if !utf8.ValidString(got) || len(got) > previewChars+len("…") {
		t.Errorf("excerpt of %d bytes", len(got))
	}
}

func TestItemTexts_NamesEachTextOnce(t *testing.T) {
	t.Parallel()

	same := []contextItem{{text: "same"}, {Title: "empty"}}
	c := &contextFile{Categories: []contextCategory{{Preview: []contextItem{{text: "one"}}, Children: []contextChild{
		{Preview: same}, {Preview: []contextItem{{text: "same"}}},
	}}}}

	texts := itemTexts(c)
	if len(texts) != 2 || texts[c.Categories[0].Preview[0].TextID] != "one" || texts[same[0].TextID] != "same" {
		t.Errorf("texts = %v of %+v", texts, c)
	}

	if same[1].TextID != "" {
		t.Error("an item without a text has an id")
	}
}
