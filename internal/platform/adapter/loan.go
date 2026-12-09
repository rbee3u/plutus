package adapter

import (
	"slices"
	"strings"

	"github.com/rbee3u/plutus/internal/shared/decimal"
)

// TypeLoans is the selected product account that reports outstanding
// collateralized loans. Loan positions describe value already represented by
// balances and other selected accounts; they never add value themselves.
const TypeLoans AccountType = "loans"

// LoanAsset is one asset amount on one side of a loan position.
type LoanAsset struct {
	AssetSymbol string `json:"assetSymbol"`
	Amount      string `json:"amount"`
}

// LoanPosition is one outstanding loan order or one platform aggregate.
// LTV and its thresholds are reported by the platform and are never calculated
// by Plutus. A nil LTV is unknown, not zero.
type LoanPosition struct {
	PositionKey      string
	LoanAssets       []LoanAsset
	CollateralAssets []LoanAsset
	LTV              *string
	MarginCallLTV    *string
	LiquidationLTV   *string
}

// LoanPositionAssets is the persisted JSON payload for the two asset sides.
type LoanPositionAssets struct {
	LoanAssets       []LoanAsset `json:"loanAssets"`
	CollateralAssets []LoanAsset `json:"collateralAssets"`
}

// ReportedLoanRate reads a platform-reported loan ratio that Plutus displays as
// reported. An absent value stays unknown; a present malformed or negative value
// fails normalization because the platform changed a field Plutus relies on.
func ReportedLoanRate(where, name, value string) (*string, error) {
	return normalizeLoanRate(where, name, OptionalText(value))
}

// OptionalLoanRate keeps an optional threshold absent or unknown when it is
// missing, malformed, or negative. Thresholds are display metadata, so they never
// fail an account; LTV itself must use ReportedLoanRate.
func OptionalLoanRate(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	rate, ok := decimal.Parse(value)
	if !ok || rate.Sign() < 0 {
		return nil
	}
	return new(decimal.Format(rate))
}

// NormalizeLoanPosition validates both asset sides and the optional reported
// ratios. A malformed present value fails normalization; absence stays unknown.
func NormalizeLoanPosition(where string, input *LoanPosition) (LoanPosition, error) {
	if input == nil {
		return LoanPosition{}, Malformed(where, "loan position")
	}
	p := *input
	if p.PositionKey == "" || len(p.PositionKey) > 255 {
		return p, Malformed(where, "loan position id")
	}
	var err error
	if p.LoanAssets, err = normalizeLoanAssets(where, "loan", p.LoanAssets); err != nil {
		return p, err
	}
	if p.CollateralAssets, err = normalizeLoanAssets(where, "collateral", p.CollateralAssets); err != nil {
		return p, err
	}
	if len(p.LoanAssets) == 0 {
		return p, Malformed(where, "loan assets")
	}
	if len(p.CollateralAssets) == 0 {
		return p, Malformed(where, "collateral assets")
	}
	for _, field := range []struct {
		name  string
		value **string
	}{
		{"LTV", &p.LTV},
		{"margin call LTV", &p.MarginCallLTV},
		{"liquidation LTV", &p.LiquidationLTV},
	} {
		normalized, err := normalizeLoanRate(where, field.name, *field.value)
		if err != nil {
			return p, err
		}
		*field.value = normalized
	}
	return p, nil
}

func normalizeLoanAssets(where, side string, assets []LoanAsset) ([]LoanAsset, error) {
	out := make([]LoanAsset, 0, len(assets))
	seen := make(map[string]bool, len(assets))
	for _, asset := range assets {
		symbol := strings.ToUpper(strings.TrimSpace(asset.AssetSymbol))
		if symbol == "" || len(symbol) > 64 {
			return nil, Malformed(where, side+" asset symbol")
		}
		if seen[symbol] {
			return nil, Malformed(where, "duplicate "+side+" asset "+symbol)
		}
		amount, err := Decimal(where, side+" amount of "+symbol, asset.Amount)
		if err != nil {
			return nil, err
		}
		if amount.Sign() <= 0 {
			return nil, Malformed(where, "positive "+side+" amount of "+symbol)
		}
		seen[symbol] = true
		out = append(out, LoanAsset{AssetSymbol: symbol, Amount: decimal.Format(amount)})
	}
	slices.SortFunc(out, func(a, b LoanAsset) int { return strings.Compare(a.AssetSymbol, b.AssetSymbol) })
	return out, nil
}

func normalizeLoanRate(where, name string, value *string) (*string, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	rate, err := Decimal(where, name, *value)
	if err != nil {
		return nil, err
	}
	if rate.Sign() < 0 {
		return nil, Malformed(where, "nonnegative "+name)
	}
	return new(decimal.Format(rate)), nil
}
