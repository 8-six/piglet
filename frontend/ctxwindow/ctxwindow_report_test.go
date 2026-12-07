package ctxwindow

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSummary(t *testing.T) {
	tests := []struct {
		got, want string
	}{
		{(Data{Window: 272_000, Used: 127_100}).Summary(), "127.1k/272k (47%)"},
		{(Data{Used: 5}).Summary(), "5"},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

func TestText(t *testing.T) {
	text := sample().Text(OfContent)

	wants := []string{
		"Context m 40k/100k (40%)", "System Prompt", "75%", "  read", "relative to the content",
	}

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}

func TestJSONKeys(t *testing.T) {
	// extensions/crush writes the same keys; each side pins its own copy.
	raw := `{"model":"m","window":10,"used":4,"buffer":1,"categories":[{"id":"user","label":"User messages",` +
		`"tokens":4,"children":[{"label":"read","tokens":2}],"preview":[{"title":"t","tokens":3,"excerpt":"e"}]}]}`

	var d Data

	err := json.Unmarshal([]byte(raw), &d)
	if err != nil {
		t.Fatal(err)
	}

	back, err := json.Marshal(d)
	if err != nil || string(back) != raw {
		t.Errorf("round trip = %s, %v", back, err)
	}
}
