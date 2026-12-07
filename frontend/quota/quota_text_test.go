package quota

import "testing"

func TestCreditText(t *testing.T) {
	tests := []struct {
		name string
		in   Credits
		want string
	}{
		{"unlimited", Credits{Unlimited: true}, "unlimited"},
		{"balance", Credits{Has: true, Balance: "12.5"}, "12.5"},
		{"empty balance", Credits{Balance: "0"}, "0 (none left)"},
		{"no figure", Credits{Has: true}, "available"},
		{"none", Credits{}, "none"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := creditText(&tt.in); got != tt.want {
				t.Errorf("creditText = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSpendText(t *testing.T) {
	used, limit := 3.5, 20.0

	tests := []struct {
		name string
		in   Spend
		want string
	}{
		{"both", Spend{Used: &used, Limit: &limit, Currency: "USD", Period: "month"}, "3.5 USD of 20 USD per month"},
		{"used only", Spend{Used: &used, Currency: "USD"}, "3.5 USD"},
		{"limit only", Spend{Limit: &limit, Currency: "EUR"}, "limit 20 EUR"},
		{"nothing", Spend{}, "no limit set"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := spendText(&tt.in); got != tt.want {
				t.Errorf("spendText = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFormatValue(t *testing.T) {
	tests := []struct {
		value float64
		unit  string
		want  string
	}{
		{42, "", "42"}, {2.5, "msgs", "2.5 msgs"}, {27_600, "tokens", "27.6k tokens"},
	}

	for _, tt := range tests {
		if got := formatValue(tt.value, tt.unit); got != tt.want {
			t.Errorf("formatValue(%v, %q) = %q, want %q", tt.value, tt.unit, got, tt.want)
		}
	}
}

func TestPadCutsAndFills(t *testing.T) {
	if got := pad("ab", 5); got != "ab   " {
		t.Errorf("pad fill = %q", got)
	}

	if got := pad("abcdefgh", 4); len([]rune(got)) != 4 {
		t.Errorf("pad cut = %q, want 4 cells", got)
	}
}
