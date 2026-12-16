package completion

import (
	"reflect"
	"testing"
)

func TestFilter(t *testing.T) {
	items := []Item{{"plan", "primary"}, {"general", "mode"}}
	for _, tt := range []struct {
		prefix string
		want   []Item
	}{
		{"", items}, {"P", items[:1]}, {"plan", nil}, {"PLAN", nil}, {"plan ", nil}, {"missing", nil},
	} {
		t.Run(tt.prefix, func(t *testing.T) {
			if got := Filter(tt.prefix, items); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Filter(%q) = %v, want %v", tt.prefix, got, tt.want)
			}
		})
	}
}
