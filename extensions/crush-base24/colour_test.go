package crushbase24

import "testing"

func TestEnsureRaisesContrast(t *testing.T) {
	bg, _ := parseHex("#1e1e2e")
	fg, _ := parseHex("#cdd6f4")
	dim, _ := parseHex("#45475a")

	if got := contrast(ensure(dim, bg, fg, 3), bg); got < 3 {
		t.Errorf("ensure gave %.2f:1", got)
	}
}

func TestParseAndContrast(t *testing.T) {
	black, err := parseHex("#000000")
	if err != nil {
		t.Fatal(err)
	}

	white, err := parseHex(" ffffff ")
	if err != nil {
		t.Fatal(err)
	}

	if black.hex() != "#000000" || white.hex() != "#ffffff" || contrast(black, white) != 21 {
		t.Fatal("black and white conversion or contrast failed")
	}

	_, err = parseHex("bad")
	if err == nil {
		t.Fatal("invalid colour accepted")
	}
}
