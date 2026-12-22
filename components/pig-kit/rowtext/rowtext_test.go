package rowtext

import "testing"

func TestCount_UsesLowercaseKAndDropsZeroTenths(t *testing.T) {
	cases := map[int]string{
		0: "0", 950: "950", 1000: "1k", 1500: "1.5k", 127000: "127k", 200000: "200k", 1200000: "1.2M",
	}

	for n, want := range cases {
		if got := Count(n); got != want {
			t.Errorf("Count(%d) = %q, want %q", n, got, want)
		}
	}
}
