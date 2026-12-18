package seed

import (
	"fmt"
	"math/big"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

func validateReport(r *adapter.AccountReport) error {
	if r.Status != adapter.StatusSucceeded || r.CollectedAt.IsZero() {
		return fmt.Errorf("successful report needs status and observation time")
	}
	seen := map[string]bool{}
	for _, v := range r.Balances {
		if v.AssetSymbol == "" || seen[v.AssetSymbol] || !decimal.Valid(v.Equity) {
			return fmt.Errorf("invalid or duplicate balance")
		}
		if v.CollateralFactor != nil {
			factor, ok := decimal.Parse(*v.CollateralFactor)
			if !decimal.Valid(*v.CollateralFactor) || !ok || factor.Sign() < 0 || factor.Cmp(big.NewRat(1, 1)) > 0 {
				return fmt.Errorf("invalid collateral factor for %s", v.AssetSymbol)
			}
		}
		seen[v.AssetSymbol] = true
	}
	if r.AccountType == "earn" {
		if err := adapter.CheckEarnPositions(r.EarnPositions, r.Balances); err != nil {
			return err
		}
	} else if len(r.EarnPositions) != 0 {
		return fmt.Errorf("earn descriptions require an earn account")
	}
	for _, p := range r.Positions {
		if p.PositionKey == "" || p.FuturesContract.Symbol == "" || !decimal.Valid(p.SourceQuantity) || decimal.ParseOrZero(p.SourceQuantity).Sign() <= 0 {
			return fmt.Errorf("invalid position identity or quantity")
		}
		if (p.FuturesContract.Kind == adapter.KindLinearDelivery || p.FuturesContract.Kind == adapter.KindInverseDelivery) && p.FuturesContract.ExpiryAt == nil {
			return fmt.Errorf("delivery FuturesContract requires expiry")
		}
	}
	for _, p := range r.DualPositions {
		if p.PositionKey == "" || !decimal.Valid(p.Principal) || decimal.ParseOrZero(p.Principal).Sign() <= 0 {
			return fmt.Errorf("invalid dual subscription")
		}
	}
	return nil
}
