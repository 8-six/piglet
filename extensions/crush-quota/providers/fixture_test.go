package providers

import (
	"slices"
	"testing"
)

func TestWindowSummaries(t *testing.T) {
	q := &Quota{Windows: []Window{{Label: "Daily", Used: 25}, {Label: "Weekly", Used: 75}}}
	if got := Labels(q); !slices.Equal(got, []string{"Daily", "Weekly"}) {
		t.Errorf("labels = %v", got)
	}

	if got := Used(q); !slices.Equal(got, []float64{25, 75}) {
		t.Errorf("used = %v", got)
	}
}
