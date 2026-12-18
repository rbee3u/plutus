package adapter

import (
	"math/big"
	"testing"

	"github.com/rbee3u/plutus/internal/shared/decimal"
)

func ratOf(t *testing.T, value string) *big.Rat {
	t.Helper()
	out, ok := decimal.Parse(value)
	if !ok {
		t.Fatalf("invalid decimal %q", value)
	}
	return out
}

func TestEffectiveCollateralFactorBlendsValueTiers(t *testing.T) {
	t.Parallel()
	tiers := []CollateralTier{
		{Floor: ratOf(t, "0"), Cap: ratOf(t, "10"), Rate: ratOf(t, "1")},
		{Floor: ratOf(t, "10"), Cap: ratOf(t, "20"), Rate: ratOf(t, "0.9")},
		{Floor: ratOf(t, "20"), Rate: ratOf(t, "0.7")},
	}
	for _, tc := range []struct{ amount, want string }{
		{"5", "1"},
		{"10", "1"},
		{"20", "0.95"},
		{"50", "0.8"},
	} {
		got, ok := EffectiveCollateralFactor(ratOf(t, tc.amount), tiers)
		if !ok || decimal.Format(got) != tc.want {
			t.Errorf("amount %s: factor %v ok=%v, want %s", tc.amount, got, ok, tc.want)
		}
	}
	if _, ok := EffectiveCollateralFactor(ratOf(t, "21"), tiers[:2]); ok {
		t.Fatal("amount beyond the last finite tier was extrapolated")
	}
}

func TestEffectiveCollateralFactorRejectsInvalidTiers(t *testing.T) {
	t.Parallel()
	valid := []CollateralTier{{Floor: ratOf(t, "0"), Cap: ratOf(t, "10"), Rate: ratOf(t, "1")}}
	for name, tiers := range map[string][]CollateralTier{
		"empty":       nil,
		"starts late": {{Floor: ratOf(t, "1"), Rate: ratOf(t, "1")}},
		"gap":         {{Floor: ratOf(t, "0"), Cap: ratOf(t, "10"), Rate: ratOf(t, "1")}, {Floor: ratOf(t, "11"), Rate: ratOf(t, "1")}},
		"inverted":    {{Floor: ratOf(t, "0"), Cap: ratOf(t, "0"), Rate: ratOf(t, "1")}},
		"over one":    {{Floor: ratOf(t, "0"), Cap: ratOf(t, "10"), Rate: ratOf(t, "1.1")}},
		"negative":    {{Floor: ratOf(t, "0"), Cap: ratOf(t, "10"), Rate: ratOf(t, "-0.1")}},
		"nil rate":    {{Floor: ratOf(t, "0"), Cap: ratOf(t, "10")}},
	} {
		if _, ok := EffectiveCollateralFactor(ratOf(t, "5"), tiers); ok {
			t.Errorf("%s: accepted invalid tiers", name)
		}
	}
	if _, ok := EffectiveCollateralFactor(nil, valid); ok {
		t.Fatal("nil amount accepted")
	}
}

func TestShortHedgeBaseAssetsRequiresUsdLinearPerpetualShort(t *testing.T) {
	t.Parallel()
	position := func(kind, side, base, quote, settlement string) Position {
		return Position{Side: side, FuturesContract: FuturesContract{Kind: kind, BaseAssetSymbol: base, QuoteAssetSymbol: quote, SettlementAssetSymbol: settlement}}
	}
	got := ShortHedgeBaseAssets([]Position{
		position(KindLinearPerpetual, SideShort, "BTC", "USDT", "USDT"),
		position(KindLinearPerpetual, SideShort, "ETH", "USD", "USDC"),
		position(KindLinearPerpetual, SideLong, "SOL", "USDT", "USDT"),
		position(KindInversePerpetual, SideShort, "XRP", "USD", "XRP"),
		position(KindLinearDelivery, SideShort, "DOGE", "USDT", "USDT"),
		position(KindLinearPerpetual, SideShort, "ADA", "BTC", "BTC"),
		position(KindLinearPerpetual, SideShort, "", "USDT", "USDT"),
	})
	if len(got) != 2 || !got["BTC"] || !got["ETH"] {
		t.Fatalf("short hedge bases = %v", got)
	}
}
