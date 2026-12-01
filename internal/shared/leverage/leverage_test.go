package leverage

import (
	"math/big"
	"testing"
)

func textPtr(value string) *string { return &value }

func TestSupports(t *testing.T) {
	t.Parallel()

	cases := []struct {
		platform    string
		accountType string
		want        bool
	}{
		{"binance", "portfolio_margin", true},
		{"okx", "trading", true},
		{"bybit", "unified", true},
		{"kraken", "main", true},
		{"binance", "spot", false},
		{"okx", "funding", false},
		{"unknown", "trading", false},
	}
	for _, tc := range cases {
		if got := Supports(tc.platform, tc.accountType); got != tc.want {
			t.Errorf("Supports(%s, %s) = %v, want %v", tc.platform, tc.accountType, got, tc.want)
		}
	}
}

func TestMeasureOfRejectsUnknownInputs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		equity *string
		notion []*string
	}{
		{"missing equity", nil, []*string{textPtr("300")}},
		{"zero equity", textPtr("0"), []*string{textPtr("300")}},
		{"negative equity", textPtr("-100"), []*string{textPtr("300")}},
		{"invalid equity", textPtr("abc"), []*string{textPtr("300")}},
		{"missing notional", textPtr("100"), []*string{nil}},
		{"unknown notional", textPtr("100"), []*string{textPtr("")}},
		{"negative notional", textPtr("100"), []*string{textPtr("-1")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, ok := MeasureOf(tc.equity, tc.notion); ok {
				t.Fatal("expected an unknown measure")
			}
		})
	}
}

func TestMeasureOfDoesNotRound(t *testing.T) {
	t.Parallel()

	measure, ok := MeasureOf(textPtr("100"), []*string{textPtr("300.0001")})
	if !ok {
		t.Fatal("expected a known measure")
	}
	if measure.Leverage.Cmp(big.NewRat(3000001, 1000000)) != 0 {
		t.Fatalf("leverage: %s", measure.Leverage.RatString())
	}
	if !Exceeds(measure.Leverage, big.NewRat(3, 1)) {
		t.Fatal("3.000001 must exceed 3")
	}
}

func TestExceedsIsStrict(t *testing.T) {
	t.Parallel()

	three := big.NewRat(3, 1)
	if Exceeds(big.NewRat(3, 1), three) {
		t.Fatal("3 must not exceed 3")
	}
	if !Exceeds(big.NewRat(7, 2), three) {
		t.Fatal("3.5 must exceed 3")
	}
	if Exceeds(nil, three) || Exceeds(three, nil) {
		t.Fatal("unknown inputs never exceed")
	}
}

func TestMeasureOfSumsNotionals(t *testing.T) {
	t.Parallel()

	measure, ok := MeasureOf(textPtr("1000"), []*string{textPtr("1000"), textPtr("2000")})
	if !ok {
		t.Fatal("expected a known measure")
	}
	if measure.Notional.Cmp(big.NewRat(3000, 1)) != 0 {
		t.Fatalf("notional: %s", measure.Notional.RatString())
	}
	if measure.Leverage.Cmp(big.NewRat(3, 1)) != 0 {
		t.Fatalf("leverage: %s", measure.Leverage.RatString())
	}
}
