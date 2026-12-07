package providers

import (
	"os"
	"testing"
)

// Fixture reads a file of a package's testdata directory.
func Fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile("testdata/" + name) //nolint:gosec // the test's own fixture
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// Labels lists the labels of q's windows in order.
func Labels(q *Quota) []string {
	labels := make([]string, 0, len(q.Windows))
	for _, w := range q.Windows {
		labels = append(labels, w.Label)
	}

	return labels
}

// Used lists the used percents of q's windows in order.
func Used(q *Quota) []float64 {
	used := make([]float64, 0, len(q.Windows))
	for _, w := range q.Windows {
		used = append(used, w.Used)
	}

	return used
}
