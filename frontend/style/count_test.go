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

func TestShortAndPercent(t *testing.T) {
	tests := []struct {
		got, want string
	}{
		{Short(842), "842"},
		{Short(1_100), "1.1k"},
		{Short(272_000), "272k"},
		{Short(127_100), "127.1k"},
		{Short(1_200_000), "1.2M"},
		{Percent(0.4), "0.4%"},
		{Percent(47.2), "47%"},
		{Percent(0), "0%"},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
