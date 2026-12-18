import type { ReactNode } from "react";
import type { PositionRow } from "@/api";
import {
  presentNumber,
  formatAmount,
  formatDecimal,
  formatLeverage,
  formatPercent,
  parseDecimal,
  plainNumberText,
  type NumberKind,
} from "@/shared/lib/amount";
import { formatContractSize } from "@/shared/lib/contract";
import { formatInstant } from "@/shared/lib/datetime";
import { Badge } from "@/shared/ui/Badge";
import { HoverCard, HoverDetails } from "@/shared/ui/HoverDetails";
import type { DataRow } from "@/shared/ui/DataTable";
import { NumericText } from "@/shared/ui/NumericText";
import { ObservedCell } from "@/shared/ui/ObservedCell";
import shared from "@/shared/styles/page.module.css";

export const POSITION_COLUMNS = [
  { key: "symbol", header: "Symbol", nowrap: true },
  { key: "side", header: "Side", nowrap: true, width: "80px" },
  { key: "size", header: "Size", numeric: true, nowrap: true, width: "110px" },
  { key: "entryPrice", header: "Entry price", numeric: true, nowrap: true, width: "120px" },
  { key: "markPrice", header: "Mark price", numeric: true, nowrap: true, width: "120px" },
  {
    key: "liquidationPrice",
    header: "Liquidation price",
    headerContent: <span aria-hidden="true">Liq. price</span>,
    numeric: true,
    nowrap: true,
    width: "120px",
  },
  { key: "unrealizedPnl", header: "Unrealized PnL", numeric: true, nowrap: true, width: "130px" },
  { key: "margin", header: "Margin", numeric: true, nowrap: true, width: "118px" },
  { key: "issues", header: "Issues", nowrap: true, width: "100px" },
];

function amountCell(
  value: string | null | undefined,
  currency?: string | null,
  kind: NumberKind = "quantity",
) {
  if (value == null || currency === null)
    return <span title="Amount or currency is unavailable.">—</span>;
  const unit = currency ? ` ${currency}` : "";
  return <NumericText>{`${presentNumber(value, kind).text}${unit}`}</NumericText>;
}

const SINGLE_COIN_LEVERAGE_REASONS: Record<string, string> = {
  contract_metadata_unavailable: "Contract metadata unavailable.",
  position_size_unavailable: "Position size unavailable.",
  position_mark_price_unavailable: "Position mark price unavailable.",
  position_pnl_unavailable: "Position PnL unavailable.",
  collateral_quantity_unavailable: "Collateral quantity unavailable.",
  collateral_price_unavailable: "Collateral price unavailable.",
  collateral_rate_unavailable: "Collateral rate unavailable.",
};

function pnlPresentation(value: string | null | undefined, currency?: string | null) {
  if (value == null || currency === null) {
    return {
      body: <span title="Amount or currency is unavailable.">—</span>,
      accessible: "unavailable",
    };
  }
  const parsed = parseDecimal(value);
  if (!parsed) {
    return {
      body: <span title="Amount is unavailable.">—</span>,
      accessible: "unavailable",
    };
  }
  const unit = currency ? ` ${currency}` : "";
  const sign = parsed.gt(0) ? "+" : "";
  const className = parsed.gt(0)
    ? shared.pnlPositive
    : parsed.lt(0)
      ? shared.pnlNegative
      : shared.pnlNeutral;
  const presented = presentNumber(value, "quantity");
  return {
    body: (
      <span className={className}>
        <NumericText>{`${sign}${presented.text}${unit}`}</NumericText>
      </span>
    ),
    accessible: `${sign}${presented.plainText}${unit}`,
  };
}

function singleCoinLeverageValue(item: PositionRow): {
  value: string;
  tone: "normal" | "danger" | "muted";
  reason?: string;
} | null {
  if (item.singleCoinLeverageState == null) return null;
  if (item.singleCoinLeverageState === "infinite") {
    return { value: "∞", tone: "danger" };
  }
  if (item.singleCoinLeverageState === "computed" && item.singleCoinLeverage != null) {
    const parsed = parseDecimal(item.singleCoinLeverage);
    if (parsed) {
      return {
        value: formatLeverage(item.singleCoinLeverage),
        tone: parsed.lt(0) ? "danger" : "normal",
      };
    }
  }
  const reason = item.singleCoinLeverageReason
    ? SINGLE_COIN_LEVERAGE_REASONS[item.singleCoinLeverageReason]
    : undefined;
  return { value: "—", tone: "muted", reason };
}

function pnlCell(
  item: PositionRow,
  value: string | null | undefined,
  currency: string | null | undefined,
  showLeverage: boolean,
) {
  const pnl = pnlPresentation(value, currency);
  const leverage = showLeverage ? singleCoinLeverageValue(item) : null;
  if (!leverage) return pnl.body;
  const leverageLine =
    leverage.tone === "muted" ? "unavailable" : `Single-coin leverage: ${leverage.value}`;
  const name =
    leverage.tone === "muted"
      ? `Unrealized PnL for ${item.futuresSymbol}: ${pnl.accessible}. Single-coin leverage unavailable${
          leverage.reason ? `: ${leverage.reason}` : "."
        }`
      : `Unrealized PnL for ${item.futuresSymbol}: ${pnl.accessible}. ${leverageLine}.`;
  return (
    <HoverDetails label={pnl.body} name={name}>
      <p>
        Single-coin leverage{" "}
        <span
          className={
            leverage.tone === "danger"
              ? shared.pnlNegative
              : leverage.tone === "muted"
                ? shared.pnlNeutral
                : undefined
          }
        >
          {leverage.value}
        </span>
      </p>
      {leverage.reason ? <p>{leverage.reason}</p> : null}
    </HoverDetails>
  );
}

export function positionMarginDescription(item: PositionRow): string {
  const leverage = item.displayLeverage;
  if (item.marginSetting === "isolated") {
    return leverage == null ? "isolated" : `${formatLeverage(leverage)} isolated`;
  }
  if (item.portfolioMargin) return "portfolio margin";
  if (item.marginSetting === "cross") {
    return leverage == null ? "cross" : `${formatLeverage(leverage)} cross`;
  }
  return "margin mode unavailable";
}

/** Contract facts in Catalog futures column order, with the Catalog values. */
export function contractDetailRows(item: PositionRow, timezone?: string) {
  const delivery = item.kind.endsWith("_delivery");
  const rows: Array<{ label: string; value: ReactNode }> = [
    { label: "Base", value: item.baseAssetSymbol ?? "—" },
    { label: "Quote", value: item.quoteAssetSymbol ?? "—" },
    { label: "Settle", value: item.settlementAssetSymbol ?? "—" },
  ];
  if (delivery) {
    rows.push({
      label: "Expiry",
      value: item.expiryAt ? formatInstant(item.expiryAt, timezone) : "—",
    });
  }
  rows.push({
    label: "Contract size",
    value: <NumericText>{formatContractSize(item)}</NumericText>,
  });
  return rows;
}

export function entryNotionalUsd(item: PositionRow): string | null {
  if (item.entryPrice == null) return null;
  const size = parseDecimal(item.size);
  if (!size) return null;
  if (item.kind.startsWith("inverse_")) {
    return size.abs().toFixed();
  }
  const price = parseDecimal(item.entryPrice);
  if (!price || price.lte(0)) return null;
  return size.abs().times(price).toFixed();
}

function priceCell(
  price: string | null | undefined,
  notionalValue: string | null | undefined,
  label: string,
  symbol: string,
) {
  if (price == null) {
    return <span title="Price is unavailable.">—</span>;
  }
  const priceText = presentNumber(price, "price").text;
  const notional = formatAmount(notionalValue);
  const notionalText = notional === "—" ? "—" : `$${notional}`;
  return (
    <HoverDetails
      label={<NumericText>{priceText}</NumericText>}
      name={`${label} for ${symbol}: ${plainNumberText(priceText)}`}
    >
      <p>
        <NumericText>{`Notional: ${notionalText}`}</NumericText>
      </p>
    </HoverDetails>
  );
}

/** A positive platform-reported liquidation price; zero and negative values are unavailable. */
export function liquidationPriceValue(item: PositionRow): ReturnType<typeof parseDecimal> {
  const value = parseDecimal(item.liquidationPrice);
  return value && value.gt(0) ? value : null;
}

/**
 * The displayed Mark-based distance to the liquidation price. It is a display
 * derivation from two reported prices, not a risk score or a prediction.
 */
export function liquidationDistance(item: PositionRow): {
  percent: string;
  direction: "above" | "below" | "at";
} | null {
  const price = liquidationPriceValue(item);
  const mark = parseDecimal(item.markPrice);
  if (!price || !mark || !mark.gt(0)) return null;
  const direction = price.gt(mark) ? "above" : price.lt(mark) ? "below" : "at";
  if (direction === "at") return { percent: "0.00%", direction };
  return {
    percent: formatPercent(price.minus(mark).abs().div(mark).toString()),
    direction,
  };
}

export function liquidationPriceDescription(item: PositionRow): string | null {
  const distance = liquidationDistance(item);
  if (!distance) return null;
  if (distance.direction === "at") return "Liquidation price is at Mark.";
  return `Liquidation price is ${distance.percent} ${distance.direction} Mark.`;
}

/** Cross and portfolio margin can liquidate shared collateral, not one position alone. */
export function liquidationPriceCaveat(item: PositionRow): string | null {
  if (item.portfolioMargin && item.marginSetting !== "isolated") {
    return "Portfolio margin liquidates at the risk-unit or account level; this value is the platform's estimate.";
  }
  if (item.marginSetting === "cross") {
    return "Cross margin uses shared collateral; this estimate can move with other positions.";
  }
  return null;
}

/** Why a successful report has no positive liquidation price. */
export function liquidationPriceUnavailableReason(item: PositionRow): string {
  if (item.platform === "kraken") {
    return "Kraken reported no liquidation threshold for this position. A zero threshold is unavailable.";
  }
  if (item.portfolioMargin && item.marginSetting !== "isolated") {
    switch (item.platform) {
      case "binance":
        return "Binance portfolio margin reported no position liquidation price for this risk unit.";
      case "okx":
        return "OKX portfolio margin does not provide a position liquidation price.";
      case "bybit":
        return "Bybit portfolio margin does not provide a position liquidation price.";
      default:
        return "Portfolio margin did not report a position liquidation price.";
    }
  }
  if (item.platform === "bybit") {
    return "Bybit reported no liquidation price; it omits the estimate when it falls outside the contract price limits.";
  }
  if (item.marginSetting === "cross") {
    return "Cross margin uses shared collateral; the platform reported no position liquidation price.";
  }
  return "The platform reported no liquidation price for this position.";
}

function liquidationPriceSource(item: PositionRow): string {
  return item.platform === "kraken"
    ? "Reported by Kraken's open-positions feed."
    : "Platform-reported liquidation price.";
}

function liquidationPriceCell(item: PositionRow) {
  const price = liquidationPriceValue(item);
  if (!price) {
    const reason = liquidationPriceUnavailableReason(item);
    return (
      <HoverDetails
        label={<span className={shared.muted}>—</span>}
        name={`Liquidation price unavailable for ${item.futuresSymbol}: ${reason}`}
      >
        <p>Liquidation price unavailable.</p>
        <p className={shared.cellMeta}>{reason}</p>
      </HoverDetails>
    );
  }
  const priceText = presentNumber(item.liquidationPrice, "price").text;
  const distance = liquidationPriceDescription(item);
  const caveat = liquidationPriceCaveat(item);
  return (
    <HoverDetails
      label={<NumericText>{priceText}</NumericText>}
      name={`Liquidation price for ${item.futuresSymbol}: ${plainNumberText(priceText)}${
        distance ? `. ${distance}` : ""
      }`}
    >
      <p>
        {liquidationPriceSource(item)}
        {distance ? (
          <>
            <br />
            {distance}
          </>
        ) : null}
      </p>
      {caveat ? <p className={shared.cellMeta}>{caveat}</p> : null}
    </HoverDetails>
  );
}

export function positionRow(item: PositionRow, timezone?: string, historical = false): DataRow {
  const delivery = item.kind.endsWith("_delivery");
  const marginLabel =
    item.settlementMargin != null && item.settlementAssetSymbol
      ? `${formatDecimal(item.settlementMargin)} ${item.settlementAssetSymbol}`
      : "—";
  return {
    id: `${item.accountId}-${item.futuresContractId}-${item.positionKey}`,
    symbol: (
      <HoverDetails
        label={item.futuresSymbol}
        name={`Contract details for ${item.futuresSymbol}`}
        preferredPlacement="right"
      >
        <HoverCard
          title={item.futuresSymbol}
          tags={[
            item.kind.startsWith("inverse_") ? "Inverse" : "Linear",
            delivery ? "Delivery" : "Perpetual",
          ]}
        >
          <dl>
            {contractDetailRows(item, timezone).map(({ label, value }) => (
              <div key={label}>
                <dt>{label}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
        </HoverCard>
      </HoverDetails>
    ),
    side: (
      <Badge
        tone={item.positionMode === "one_way" ? "neutral" : item.side === "long" ? "good" : "bad"}
      >
        {item.positionMode === "one_way" ? "Both" : item.side === "long" ? "Long" : "Short"}
      </Badge>
    ),
    size: amountCell(item.size, item.sizeSymbol ?? null),
    entryPrice: priceCell(
      item.entryPrice,
      entryNotionalUsd(item),
      "Entry price details",
      item.futuresSymbol,
    ),
    markPrice: priceCell(
      item.markPrice,
      item.notionalUsd,
      "Mark price details",
      item.futuresSymbol,
    ),
    liquidationPrice: liquidationPriceCell(item),
    margin: (
      <HoverDetails
        className={shared.positionMarginTrigger}
        label={<NumericText>{marginLabel}</NumericText>}
        name={`Margin details for ${item.futuresSymbol}: ${plainNumberText(marginLabel)}`}
      >
        <p>
          <NumericText>{positionMarginDescription(item)}</NumericText>
        </p>
      </HoverDetails>
    ),
    unrealizedPnl: pnlCell(
      item,
      item.unrealizedPnl,
      item.settlementAssetSymbol ?? null,
      !historical,
    ),
    issues: (
      <ObservedCell
        observedAt={item.reportObservedAt}
        freshness={item.freshness}
        issues={item.issues}
        name={item.futuresSymbol}
        timezone={timezone}
      />
    ),
  };
}
