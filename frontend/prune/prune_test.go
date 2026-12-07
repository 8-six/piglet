package prune

import "testing"

func TestShownNeedsAReport(t *testing.T) {
	tests := []struct {
		name string
		data Data
		want bool
	}{
		{"nothing", Data{}, false},
		{"enabled", Data{Enabled: true}, true},
		{"has requests", Data{Requests: 2}, true},
		{"saved tokens", Data{Applied: Applied{Tokens: 5}}, true},
		{"compress only", Data{Compress: Compress{Enabled: true}}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.data.Shown(); got != tt.want {
				t.Errorf("Shown = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSavedIsPerKind(t *testing.T) {
	d := Data{Applied: Applied{ByKind: map[string]int{"duplicate": 12}}}

	if d.Saved("duplicate") != 12 || d.Saved("failed") != 0 {
		t.Errorf("Saved = %d and %d, want 12 and 0", d.Saved("duplicate"), d.Saved("failed"))
	}
}
