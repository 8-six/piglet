package engine

import (
	"reflect"
	"testing"
)

func TestCompletions(t *testing.T) {
	tests := []struct {
		prefix string
		want   []string
	}{
		{"", []string{"now", "on", "off"}},
		{"O", []string{"on", "off"}},
		{"now", nil},
		{"on", nil},
		{"off", nil},
		{"OFF", nil},
		{"now ", nil},
		{"unknown", nil},
	}
	for _, tt := range tests {
		t.Run(tt.prefix, func(t *testing.T) {
			var got []string

			for _, item := range Completions(tt.prefix) {
				if item.Description == "" {
					t.Error("missing description")
				}

				got = append(got, item.Value)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
