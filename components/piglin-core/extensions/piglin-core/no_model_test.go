package piglincore

import "testing"

func TestNeedsModel_HoldsOnlyTypedMessagesWithoutAModel(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		model, source, text string
		want                bool
	}{
		{"", "interactive", "hello", true},
		{"unknown", "interactive", "/tmp/x fails", true},
		{"unknown", "interactive", "/help", false},
		{"unknown", "extension", "hello", false},
		{"opus", "interactive", "hello", false},
	} {
		if got := needsModel(tt.model, map[string]any{"source": tt.source, "text": tt.text}); got != tt.want {
			t.Errorf("%+v = %v", tt, got)
		}
	}
}
