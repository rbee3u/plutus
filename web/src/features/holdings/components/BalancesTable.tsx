import { Info, Plus } from "lucide-react";
import { ManualActions, type ManualTarget } from "../dialogs/manual";
import { IconButton } from "@/shared/ui/IconButton";
import { iconSize } from "@/shared/icons/iconSizes";
import { NumericText } from "@/shared/ui/NumericText";
import type { AccountReport, AccountValuation, BalanceRow, Issue, NullableDecimal } from "@/api";
import {
  formatAmount,
  formatDecimal,
  formatPrice,
  formatUsd,
  parseDecimal,
} from "@/shared/lib/amount";
import { formatInstant } from "@/shared/lib/datetime";
import { NO_ACCOUNT_REPORT } from "@/shared/lib/text";
import { DataTable, type DataRow } from "@/shared/ui/DataTable";
import { HoverDetails } from "@/shared/ui/HoverDetails";
import { ObservedCell } from "@/shared/ui/ObservedCell";
import styles from "@/features/holdings/styles.module.css";
import shared from "@/shared/styles/page.module.css";

/** The balance table of one account, with row actions for manual accounts. */
export function BalancesTable({
  account,
  data,
  isPending,
  isError,
  timezone,
  onManual,
  missingReport,
}: {
  account: AccountValuation;
  data?: AccountReport;
  isPending: boolean;
  isError: boolean;
  timezone?: string;
  onManual?: (target: ManualTarget) => void;
  missingReport: boolean;
}) {
  const isManual = account.accountType === "manual";
  return (
    <>
      <div className={shared.headingRow}>
        <h3 className={styles.accountSectionTitle}>Balances</h3>
        {isManual && onManual ? (
          <IconButton
            label="Add manual balance"
            onClick={() => onManual({ identityId: account.identityId })}
          >
            <Plus size={iconSize.sm} aria-hidden="true" />
          </IconButton>
        ) : null}
      </div>
      {isManual && account.manualModifiedAt ? (
        <p className={shared.muted}>
          Collected quantities last edited {formatInstant(account.manualModifiedAt, timezone)}.
          Collection time is shown below.
        </p>
      ) : null}
      <DataTable
        caption={`Balances of ${account.accountName}`}
        columns={BALANCE_COLUMNS}
        rows={(data?.balances ?? []).map((item) => {
          const row = balanceRow(item, data?.context.timezone, data?.issues);
          if (isManual && onManual) {
            row.symbol = (
              <span className={styles.inlineActionCell}>
                <span>{row.symbol}</span>
                {item.manualChange !== "deleted" ? (
                  <ManualActions
                    identityId={item.identityId}
                    symbol={item.assetSymbol}
                    onOpen={onManual}
                  />
                ) : null}
              </span>
            );
          }
          return row;
        })}
        empty={
          isPending
            ? "Loading balances."
            : isError && !data
              ? "Balances could not be loaded. Retry above."
              : isManual && !account.reportId
                ? "No manual balances entered."
                : missingReport
                  ? NO_ACCOUNT_REPORT
                  : "No balances in this account report."
        }
      />
    </>
  );
}

const CASH_HEADER = (
  <HoverDetails
    name="Cash definition"
    className={styles.columnHeaderTrigger}
    label={
      <span className={styles.columnHeaderLabel}>
        Cash
        <Info size={iconSize.xs} aria-hidden="true" />
      </span>
    }
  >
    <p>Equity minus Unrealized PnL: the coin amount held before unrealized profit and loss.</p>
    <p>
      Debt the platform already deducts from Equity stays deducted, so a borrowed coin shows the net
      amount.
    </p>
    <p>
      A value appears only where the account reports a per-asset unrealized PnL. Spot, funding,
      earn, dual investment, manual, and classic margin balances show —.
    </p>
  </HoverDetails>
);

const CASH_UNAVAILABLE: Record<string, string> = {
  no_unrealized_pnl:
    "This account type reports no per-asset unrealized PnL, so the cash balance is unavailable.",
  unknown_equity: "This row's equity is unknown, so the cash balance is unavailable.",
  invalid_input:
    "The cash balance could not be computed from this row's equity and Unrealized PnL.",
};

const RISK_EXPOSURE_HEADER = (
  <HoverDetails
    name="Risk exposure definition"
    className={styles.columnHeaderTrigger}
    label={
      <span className={styles.columnHeaderLabel}>
        Risk exposure
        <Info size={iconSize.xs} aria-hidden="true" />
      </span>
    }
  >
    <p>
      Spot equity plus the signed coin quantity of open linear and inverse contracts in this
      account. Positive is net long; negative is net short. Inverse contracts use their mark price.
    </p>
    <p>
      Funding, earn, dual investment, other accounts, and options are not included. Available for
      supported unified accounts.
    </p>
    <p>Hover, focus, or tap a value for its USD value at the displayed Price (USD).</p>
  </HoverDetails>
);

const RISK_EXPOSURE_UNAVAILABLE: Record<string, string> = {
  not_unified: "Risk exposure is available for unified accounts only.",
  platform_pending: "Risk exposure is not yet available for this platform.",
  unknown_position_inputs:
    "Risk exposure cannot be determined because a position's size or mark price is unavailable.",
};

export const BALANCE_COLUMNS = [
  { key: "symbol", header: "Asset" },
  { key: "equity", header: "Equity", numeric: true, width: "130px" },
  {
    key: "cashBalance",
    header: "Cash",
    headerContent: CASH_HEADER,
    numeric: true,
    width: "130px",
  },
  { key: "priceUsd", header: "Price (USD)", numeric: true, width: "120px" },
  { key: "equityUsd", header: "Equity (USD)", numeric: true, width: "130px" },
  { key: "liability", header: "Liability", numeric: true, width: "120px" },
  { key: "unrealizedPnl", header: "Unrealized PnL", numeric: true, width: "130px" },
  {
    key: "riskExposure",
    header: "Risk exposure",
    headerContent: RISK_EXPOSURE_HEADER,
    numeric: true,
    width: "150px",
  },
  { key: "issues", header: "Issues", nowrap: true, width: "100px" },
];

function balancePnl(value: string | null | undefined) {
  if (value == null) return "—";
  const parsed = parseDecimal(value);
  if (!parsed || parsed.isZero()) return formatDecimal(value);
  const sign = parsed.gt(0) ? "+" : "";
  const className = parsed.gt(0) ? shared.pnlPositive : shared.pnlNegative;
  return (
    <span className={className}>
      <NumericText>{`${sign}${formatDecimal(value)}`}</NumericText>
    </span>
  );
}

export type CashBalance =
  | { kind: "value"; text: string }
  | { kind: "unavailable"; reason: "no_unrealized_pnl" | "unknown_equity" | "invalid_input" };

/**
 * The coin amount held before unrealized PnL: Equity minus Unrealized PnL. A
 * platform that deducts debt from Equity keeps that deduction, so a borrowed
 * coin shows the net amount. Accounts that report no per-asset unrealized PnL
 * cannot produce it, and unknown is never zero.
 */
export function cashBalance(item: BalanceRow, quantity: NullableDecimal | undefined): CashBalance {
  const equity = parseDecimal(quantity);
  const pnl = parseDecimal(item.unrealizedPnl);
  if (equity && pnl) return { kind: "value", text: formatDecimal(equity.minus(pnl).toString()) };
  if (!equity) return { kind: "unavailable", reason: "unknown_equity" };
  return {
    kind: "unavailable",
    reason: item.unrealizedPnl == null ? "no_unrealized_pnl" : "invalid_input",
  };
}

function cashCell(item: BalanceRow, quantity: NullableDecimal | undefined) {
  const balance = cashBalance(item, quantity);
  if (balance.kind === "value") return balance.text;
  return (
    <HoverDetails
      name={`${item.assetSymbol} cash balance unavailable`}
      label={<span className={shared.muted}>—</span>}
    >
      <p>{CASH_UNAVAILABLE[balance.reason]}</p>
    </HoverDetails>
  );
}

/** Liability already contains the unpaid interest, so the interest is disclosed rather than added. */
function balanceLiability(item: BalanceRow) {
  const interest = parseDecimal(item.interest);
  if (item.liability == null || !interest || interest.isZero()) {
    return formatDecimal(item.liability);
  }
  return (
    <HoverDetails
      name={`${item.assetSymbol} liability ${formatDecimal(item.liability)}`}
      label={<NumericText>{formatDecimal(item.liability)}</NumericText>}
    >
      <p>
        Of which unpaid interest: <NumericText>{formatDecimal(item.interest)}</NumericText>{" "}
        {item.assetSymbol}
      </p>
    </HoverDetails>
  );
}

function symbolCell(item: BalanceRow) {
  const mapped = item.canonicalAssetSymbol && item.canonicalAssetSymbol !== item.assetSymbol;
  const symbol = item.contractOnly ? (
    <HoverDetails
      className={styles.assetSymbolTrigger}
      name={item.assetSymbol}
      label={item.assetSymbol}
    >
      <p>Contract only</p>
    </HoverDetails>
  ) : (
    item.assetSymbol
  );
  if (!mapped) return symbol;
  return (
    <span className={shared.cellStack}>
      {symbol}
      <span className={shared.cellMeta}>Canonical asset: {item.canonicalAssetSymbol}</span>
    </span>
  );
}

function priceCell(item: BalanceRow) {
  if (item.priceSource === "contract" && item.priceUsd != null) {
    const source = item.priceSourceSymbol ? ` from ${item.priceSourceSymbol}` : "";
    return (
      <HoverDetails
        name={`${item.assetSymbol} contract mark price source`}
        label={<NumericText>{formatPrice(item.priceUsd)}</NumericText>}
      >
        <p>
          No spot price is available. This is the mark price{source}, shown for reference; it is not
          used for valuation.
        </p>
      </HoverDetails>
    );
  }
  if (item.noPrice || item.priceUsd == null) {
    return <span className={shared.cellMeta}>Missing price</span>;
  }
  return formatPrice(item.priceUsd);
}

export type RiskExposureUsd =
  { kind: "usd"; text: string; note?: string } | { kind: "unavailable"; text: string };

/**
 * The USD value disclosed for a known risk exposure. Zero stays zero without a
 * price; any other exposure needs a positive price. Null means the exposure is
 * absent or malformed, so no USD disclosure is rendered.
 */
export function riskExposureUsd(item: BalanceRow): RiskExposureUsd | null {
  if (item.riskExposure == null) return null;
  const exposure = parseDecimal(item.riskExposure);
  if (!exposure) return null;
  if (exposure.isZero()) return { kind: "usd", text: formatUsd("0") };
  const price = parseDecimal(item.priceUsd);
  if (!price || price.lte(0)) {
    return { kind: "unavailable", text: "USD value unavailable: price is missing." };
  }
  const text = formatUsd(exposure.times(price).toString());
  return item.priceSource === "contract"
    ? { kind: "usd", text, note: "at contract mark price" }
    : { kind: "usd", text };
}

function riskExposureCell(item: BalanceRow) {
  if (item.riskExposure != null) {
    const value = riskExposureUsd(item);
    if (!value) return formatDecimal(item.riskExposure);
    const label = formatDecimal(item.riskExposure);
    return (
      <HoverDetails
        name={`${item.assetSymbol} risk exposure ${label}`}
        label={<NumericText>{label}</NumericText>}
      >
        {value.kind === "usd" ? (
          <p>
            <NumericText>{value.text}</NumericText>
          </p>
        ) : (
          <p>{value.text}</p>
        )}
        {value.kind === "usd" && value.note ? <p className={shared.muted}>{value.note}</p> : null}
      </HoverDetails>
    );
  }
  const reason = item.riskExposureUnavailableReason;
  if (!reason) return "—";
  return (
    <HoverDetails
      name={`${item.assetSymbol} risk exposure unavailable`}
      label={<span className={shared.muted}>—</span>}
    >
      <p>{RISK_EXPOSURE_UNAVAILABLE[reason] ?? "Risk exposure is unavailable."}</p>
    </HoverDetails>
  );
}

export function balanceRow(item: BalanceRow, timezone?: string, issues: Issue[] = []): DataRow {
  const quantity = item.manualChange === "added" ? item.manualQuantity : item.equity;
  const stale = issues.find(
    (issue) => issue.accountId === item.accountId && issue.code === "stale",
  );
  return {
    id: `${item.accountId}-${item.assetId}`,
    symbol: symbolCell(item),
    equity:
      item.manualChange || item.excluded ? (
        <HoverDetails
          name={`Manual ${item.assetSymbol} quantity ${formatDecimal(quantity)}`}
          label={<NumericText>{formatDecimal(quantity)}</NumericText>}
        >
          {item.manualChange ? (
            <p>
              {item.manualChange === "added" ? (
                "Pending collection"
              ) : item.manualChange === "deleted" ? (
                "Pending removal"
              ) : (
                <>
                  Pending: <NumericText>{formatDecimal(item.manualQuantity)}</NumericText>{" "}
                  {item.assetSymbol}
                </>
              )}
            </p>
          ) : null}
          {item.excluded ? <p>Excluded</p> : null}
        </HoverDetails>
      ) : (
        formatDecimal(quantity)
      ),
    cashBalance: cashCell(item, quantity),
    liability: balanceLiability(item),
    unrealizedPnl: balancePnl(item.unrealizedPnl),
    riskExposure: riskExposureCell(item),
    priceUsd: priceCell(item),
    equityUsd: formatAmount(item.equityUsd),
    issues: (
      <ObservedCell
        observedAt={item.reportObservedAt}
        freshness={item.freshness}
        issues={stale ? [stale] : []}
        name={item.assetSymbol}
        timezone={timezone}
      />
    ),
  };
}
