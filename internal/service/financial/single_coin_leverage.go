package financial

import (
	"context"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/infra/mysql"
	"github.com/rbee3u/plutus/internal/infra/mysql/sqlcgen"
	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

// Single-coin hedge leverage states. The value is absent for infinite and
// unavailable; the reason names the missing input for unavailable.
const (
	SingleCoinLeverageComputed    = "computed"
	SingleCoinLeverageInfinite    = "infinite"
	SingleCoinLeverageUnavailable = "unavailable"
)

const (
	LeverageReasonContractMetadata = "contract_metadata_unavailable"
	LeverageReasonPositionSize     = "position_size_unavailable"
	LeverageReasonPositionMark     = "position_mark_price_unavailable"
	LeverageReasonPositionPnl      = "position_pnl_unavailable"
	LeverageReasonCollateralQty    = "collateral_quantity_unavailable"
	LeverageReasonCollateralPrice  = "collateral_price_unavailable"
	LeverageReasonCollateralRate   = "collateral_rate_unavailable"
)

// SingleCoinLeverage is the short linear perpetual notional over the
// account's same-coin collateral value plus those positions' unrealized PnL.
// It is a read-only display derivation over retained report facts and the
// account's latest effective collateral factor; filters, search, paging, and
// history do not rewrite its inputs.

type leverageGroupKey struct {
	accountID uuid.UUID
	base      string
}

type leverageGroup struct {
	positions       []int
	metadataUnknown bool
}

type leverageAccount struct {
	balances     map[string]leverageBalance
	valuations   map[uuid.UUID]*valuation.BalanceValuation
	reportCutoff *time.Time
}

type leverageBalance struct {
	assetID       uuid.UUID
	equity        *big.Rat
	unrealizedPnl *big.Rat
	valid         bool
}

// applySingleCoinLeverage fills SingleCoinLeverage fields on positions for
// eligible account/base groups. Accounts and position rows not in scope keep
// all three fields nil. Positions are mutated in place.
func (s *Service) applySingleCoinLeverage(ctx context.Context, p PortfolioContext, accounts []valuation.AccountValuation, positions []PositionRow) error {
	if len(positions) == 0 {
		return nil
	}
	byID := make(map[uuid.UUID]*valuation.AccountValuation, len(accounts))
	for i := range accounts {
		byID[accounts[i].AccountID] = &accounts[i]
	}
	groups := map[leverageGroupKey]*leverageGroup{}
	for i := range positions {
		position := &positions[i]
		account := byID[position.AccountID]
		if account == nil || !adapter.SupportedUnifiedAccount(
			adapter.Platform(account.Platform),
			adapter.AccountStructure(account.AccountStructure),
			adapter.AccountType(account.AccountType),
		) {
			continue
		}
		if position.Kind != adapter.KindLinearPerpetual || position.Side != adapter.SideShort {
			continue
		}
		quote, quoteOK := riskSymbol(position.QuoteAssetSymbol)
		settlement, settlementOK := riskSymbol(position.SettlementAssetSymbol)
		if (quoteOK && !valuation.USDQuote(quote)) || (settlementOK && !valuation.USDQuote(settlement)) {
			continue
		}
		base, ok := riskSymbol(position.BaseAssetSymbol)
		if !ok {
			setLeverageUnavailable(position, LeverageReasonContractMetadata)
			continue
		}
		unknownMetadata := !quoteOK || !settlementOK
		key := leverageGroupKey{accountID: position.AccountID, base: base}
		group := groups[key]
		if group == nil {
			group = &leverageGroup{}
			groups[key] = group
		}
		group.positions = append(group.positions, i)
		group.metadataUnknown = group.metadataUnknown || unknownMetadata
	}
	if len(groups) == 0 {
		return nil
	}

	reportIDs := make([][]byte, 0, len(groups))
	seenReports := map[uuid.UUID]bool{}
	reportAccount := map[uuid.UUID]*valuation.AccountValuation{}
	groupAccounts := make([]valuation.AccountValuation, 0)
	seenAccounts := map[uuid.UUID]bool{}
	for key := range groups {
		account := byID[key.accountID]
		if !seenAccounts[key.accountID] {
			seenAccounts[key.accountID] = true
			groupAccounts = append(groupAccounts, *account)
		}
		if account.SourceReportID != nil && !seenReports[*account.SourceReportID] {
			seenReports[*account.SourceReportID] = true
			reportIDs = append(reportIDs, account.SourceReportID[:])
			reportAccount[*account.SourceReportID] = account
		}
	}

	leverages := map[uuid.UUID]*leverageAccount{}
	for i := range groupAccounts {
		account := &groupAccounts[i]
		item := &leverageAccount{
			balances:   map[string]leverageBalance{},
			valuations: map[uuid.UUID]*valuation.BalanceValuation{},
		}
		for j := range account.BalanceValuations {
			line := &account.BalanceValuations[j]
			item.valuations[line.AssetID] = line
		}
		leverages[account.AccountID] = item
	}

	q := mysql.Queries(ctx, s.db)
	if len(reportIDs) > 0 {
		rows, err := q.ListBalancesByReports(ctx, sqlcgen.ListBalancesByReportsParams{PortfolioID: p.ID[:], ReportIds: reportIDs})
		if err != nil {
			return err
		}
		for i := range rows {
			row := &rows[i]
			reportID, err := uuid.FromBytes(row.ReportID)
			if err != nil {
				return err
			}
			account := reportAccount[reportID]
			if account == nil {
				continue
			}
			item := leverages[account.AccountID]
			if item == nil {
				continue
			}
			symbol, ok := riskSymbol(&row.AssetSymbol)
			if !ok {
				continue
			}
			assetID, err := uuid.FromBytes(row.AssetID)
			if err != nil {
				return err
			}
			equity, equityOK := decimal.Parse(row.Equity)
			var pnl *big.Rat
			pnlOK := row.UnrealizedPnl.Valid
			if pnlOK {
				pnl, pnlOK = decimal.Parse(row.UnrealizedPnl.String)
			}
			item.balances[symbol] = leverageBalance{assetID: assetID, equity: equity, unrealizedPnl: pnl, valid: equityOK && pnlOK}
		}
	}
	factorValues := map[uuid.UUID]map[uuid.UUID]*big.Rat{}
	if len(reportIDs) > 0 {
		rows, err := q.ListAccountCollateralFactorsByReports(ctx, sqlcgen.ListAccountCollateralFactorsByReportsParams{PortfolioID: p.ID[:], ReportIds: reportIDs})
		if err != nil {
			return err
		}
		for i := range rows {
			row := &rows[i]
			accountID, err := uuid.FromBytes(row.AccountID)
			if err != nil {
				return err
			}
			assetID, err := uuid.FromBytes(row.AssetID)
			if err != nil {
				return err
			}
			reportID, err := uuid.FromBytes(row.ReportID)
			if err != nil {
				return err
			}
			account := byID[accountID]
			if account == nil || account.SourceReportID == nil || *account.SourceReportID != reportID {
				continue
			}
			if factorValues[accountID] == nil {
				factorValues[accountID] = map[uuid.UUID]*big.Rat{}
			}
			if value, ok := decimal.Parse(row.Factor); ok && value.Sign() >= 0 && value.Cmp(big.NewRat(1, 1)) <= 0 {
				factorValues[accountID][assetID] = value
			}
		}
	}
	book := valuation.NewPriceBook(q, p.ID)
	if err := book.PreloadObservations(ctx, groupAccounts); err != nil {
		return err
	}

	for key, group := range groups {
		item := leverages[key.accountID]
		if item == nil {
			continue
		}
		if group.metadataUnknown {
			setLeverageGroupUnavailable(positions, group.positions, LeverageReasonContractMetadata)
			continue
		}
		collateralValue := decimal.Zero()
		balance, hasBalance := item.balances[key.base]
		if hasBalance {
			if !balance.valid {
				setLeverageGroupUnavailable(positions, group.positions, LeverageReasonCollateralQty)
				continue
			}
			qty := new(big.Rat).Sub(balance.equity, balance.unrealizedPnl)
			if qty.Sign() != 0 {
				price, ok, err := leverageBalancePrice(ctx, q, p.ID, byID[key.accountID], book, item, balance.assetID)
				if err != nil {
					return err
				}
				if !ok {
					setLeverageGroupUnavailable(positions, group.positions, LeverageReasonCollateralPrice)
					continue
				}
				if qty.Sign() > 0 {
					factor := factorValues[key.accountID][balance.assetID]
					if factor == nil {
						setLeverageGroupUnavailable(positions, group.positions, LeverageReasonCollateralRate)
						continue
					}
					collateralValue = decimal.Mul(decimal.Mul(qty, price), factor)
				} else {
					// A negative coin equity is a liability at full value, not a discounted collateral.
					collateralValue = decimal.Mul(qty, price)
				}
			}
		}

		notional := decimal.Zero()
		pnl := decimal.Zero()
		reason := ""
		for _, index := range group.positions {
			position := &positions[index]
			size, ok := decimal.Parse(derefString(position.Size))
			if !ok {
				reason = LeverageReasonPositionSize
				break
			}
			mark, ok := positiveLeverageDecimal(position.MarkPrice)
			if !ok {
				reason = LeverageReasonPositionMark
				break
			}
			positionPnl, ok := decimal.Parse(derefString(position.UnrealizedPnl))
			if !ok {
				reason = LeverageReasonPositionPnl
				break
			}
			notional = decimal.Add(notional, decimal.Mul(decimal.Abs(size), mark))
			pnl = decimal.Add(pnl, positionPnl)
		}
		if reason != "" {
			setLeverageGroupUnavailable(positions, group.positions, reason)
			continue
		}
		denominator := decimal.Add(collateralValue, pnl)
		if denominator.Sign() == 0 {
			setLeverageGroup(positions, group.positions, SingleCoinLeverageInfinite, nil, nil)
			continue
		}
		ratio := new(big.Rat).Quo(notional, denominator)
		value := decimal.Compact(ratio.FloatString(30))
		setLeverageGroup(positions, group.positions, SingleCoinLeverageComputed, &value, nil)
	}
	return nil
}

func leverageBalancePrice(ctx context.Context, q *sqlcgen.Queries, portfolioID uuid.UUID, account *valuation.AccountValuation, book *valuation.PriceBook, item *leverageAccount, assetID uuid.UUID) (*big.Rat, bool, error) {
	if line, ok := item.valuations[assetID]; ok {
		if line.Treatment == "excluded" {
			return nil, false, nil
		}
		switch line.PricingMethod {
		case "usd_parity":
			return big.NewRat(1, 1), true, nil
		case "market_price":
			if line.PriceObservationID == nil {
				return nil, false, nil
			}
			price, err := book.Observation(ctx, *line.PriceObservationID)
			if err != nil {
				return nil, false, err
			}
			if price.Sign() <= 0 {
				return nil, false, nil
			}
			return price, true, nil
		case "zero_equity":
			if account == nil || account.SourceReportID == nil {
				return nil, false, nil
			}
			if item.reportCutoff == nil {
				report, err := q.GetReport(ctx, sqlcgen.GetReportParams{PortfolioID: portfolioID[:], ID: account.SourceReportID[:]})
				if err != nil {
					return nil, false, err
				}
				cutoff := report.RecordedAt
				item.reportCutoff = &cutoff
			}
			price, err := book.Resolve(ctx, account.Platform, line.CanonicalAssetSymbol, *item.reportCutoff)
			if err != nil {
				return nil, false, err
			}
			if price.Value == nil || price.Value.Sign() <= 0 {
				return nil, false, nil
			}
			return price.Value, true, nil
		}
	}
	return nil, false, nil
}

func positiveLeverageDecimal(value *string) (*big.Rat, bool) {
	if value == nil {
		return nil, false
	}
	number, ok := decimal.Parse(*value)
	if !ok || number.Sign() <= 0 {
		return nil, false
	}
	return number, true
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func setLeverageGroup(positions []PositionRow, indexes []int, state string, value, reason *string) {
	for _, index := range indexes {
		position := &positions[index]
		position.SingleCoinLeverageState = &state
		position.SingleCoinLeverage = value
		position.SingleCoinLeverageReason = reason
	}
}

func setLeverageUnavailable(position *PositionRow, reason string) {
	state := SingleCoinLeverageUnavailable
	position.SingleCoinLeverageState = &state
	position.SingleCoinLeverage = nil
	position.SingleCoinLeverageReason = &reason
}

func setLeverageGroupUnavailable(positions []PositionRow, indexes []int, reason string) {
	setLeverageGroup(positions, indexes, SingleCoinLeverageUnavailable, nil, &reason)
}
