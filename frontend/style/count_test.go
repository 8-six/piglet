package style

import "testing"

func TestCompactCounts(t *testing.T) {
	tests := map[int]string{
		0: "0", 282: "282", 1500: "1.5k", 27600: "27.6k", 272000: "272k", 23_900_000: "23.9M", 2_000_000: "2M",
	}

	for n, want := range tests {
		if got := Compact(n); got != want {
			t.Errorf("Compact(%d) = %q, want %q", n, got, want)
		}
	}
}
