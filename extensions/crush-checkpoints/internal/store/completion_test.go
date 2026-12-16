package store

import (
	"reflect"
	"testing"
)

func TestRestoreCompletions(t *testing.T) {
	turns := []TurnInfo{{ID: 1, Label: "First prompt"}, {ID: 12, Label: "Second prompt"}, {ID: 3, Label: "Third prompt"}}

	tests := []struct {
		prefix string
		want   []Completion
	}{
		{"1", []Completion{{"12", "Second prompt"}}},
		{"#3", nil},
		{"1 F", []Completion{{"1 force", "Skip the changed-since check"}}},
		{"3", nil},
		{"#3", nil},
		{"1 force", nil},
		{"9 ", nil},
		{"1 force ", nil},
		{"1 x", nil},
	}
	for _, tt := range tests {
		t.Run(tt.prefix, func(t *testing.T) {
			if got := RestoreCompletions(tt.prefix, turns); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestForceCompletions(t *testing.T) {
	tests := []struct {
		prefix string
		want   bool
	}{{"", true}, {"FOR", true}, {"force", false}, {"FORCE", false}, {"force ", false}, {"other", false}}
	for _, tt := range tests {
		t.Run(tt.prefix, func(t *testing.T) {
			got := ForceCompletions(tt.prefix)
			if (len(got) > 0) != tt.want {
				t.Errorf("got %v, want completion %v", got, tt.want)
			}
		})
	}
}
