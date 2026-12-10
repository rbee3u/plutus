import type { ReactNode } from "react";
import type { LoanAsset, LoanPositionRow } from "@/api";
import { platformLabel, usePlatforms } from "@/shared/lib/usePlatforms";
import { formatDecimal, formatPercent } from "@/shared/lib/amount";
import { ObservedCell } from "@/shared/ui/ObservedCell";
import { DataTable } from "@/shared/ui/DataTable";
import { TableEmptyState } from "@/shared/ui/TableEmptyState";
import { holdingsAccountColumns, HoldingsFilterHeader } from "./HoldingsFilterHeader";
import type { HoldingsFilters } from "../hooks/useHoldingsFilters";
import styles from "../styles.module.css";
import shared from "@/shared/styles/page.module.css";

function assetLines(assets: LoanAsset[]): ReactNode {
  if (assets.length === 0) return <span className={shared.muted}>—</span>;
  return (
    <span className={styles.loanAssetLines}>
      {assets.map((asset) => (
        <span key={asset.assetSymbol}>{asset.assetSymbol}</span>
      ))}
    </span>
  );
}

function amountLines(assets: LoanAsset[]): ReactNode {
  if (assets.length === 0) return <span className={shared.muted}>—</span>;
  return (
    <span className={styles.loanAmountLines}>
      {assets.map((asset) => (
        <span key={asset.assetSymbol}>{formatDecimal(asset.amount)}</span>
      ))}
    </span>
  );
}

/**
 * Column widths in pixels for the 1440px desktop layout: the account-detail
 * table in Overview (1021px) and the Holdings table (1158px) keep every stated
 * width, including room for an issue badge in `Issues`; the History card is
 * 26px narrower and compresses them slightly. Each number column fits its
 * label or widest value, and `Loan asset`, `Collateral asset`, and `Issues`
 * add a left inset (50px in account details, 40px in Holdings). Holdings also
 * narrows `Platform`, `Identity`, and `Account` below the other Holdings
 * tables to fit all 11 columns. Re-derive both sets when a label, column, or
 * value changes.
 */
const DETAIL_WIDTHS = {
  loanAmounts: "100px",
  loanAssets: "136px",
  collateralAmounts: "130px",
  collateralAssets: "152px",
  ltv: "104px",
  marginCallLtv: "140px",
  liquidationLtv: "138px",
} as const;

const ACCOUNT_WIDTHS = {
  loanAmounts: "99px",
  loanAssets: "138px",
  collateralAmounts: "127px",
  collateralAssets: "142px",
  ltv: "48px",
  marginCallLtv: "114px",
  liquidationLtv: "114px",
} as const;

/** The same loan table in Holdings (with ownership columns) and account details. */
export function LoanPositionsTable({
  items,
  timezone,
  showAccount = false,
  loading = false,
  empty,
  filters,
}: {
  items: LoanPositionRow[];
  timezone?: string;
  showAccount?: boolean;
  loading?: boolean;
  empty?: ReactNode;
  filters?: HoldingsFilters;
}) {
  const platforms = usePlatforms();
  const widths = showAccount ? ACCOUNT_WIDTHS : DETAIL_WIDTHS;
  const ownershipColumns = showAccount
    ? holdingsAccountColumns(filters).map((column) => ({
        ...column,
        width: column.key === "platform" ? "97px" : "85px",
      }))
    : [];
  return (
    <DataTable
      caption="Loan positions"
      columns={[
        ...ownershipColumns,
        ...(showAccount
          ? [{ key: "accountName", header: "Account", nowrap: true, width: "82px" }]
          : []),
        {
          key: "loanAmounts",
          header: "Loan amount",
          numeric: true,
          nowrap: true,
          width: widths.loanAmounts,
        },
        {
          key: "loanAssets",
          header: "Loan asset",
          nowrap: true,
          width: widths.loanAssets,
          headerContent: filters ? (
            <HoldingsFilterHeader label="Loan asset" filterKey="symbol" filters={filters} />
          ) : undefined,
          padStart: showAccount ? "40px" : "50px",
        },
        {
          key: "collateralAmounts",
          header: "Collateral amount",
          numeric: true,
          nowrap: true,
          width: widths.collateralAmounts,
        },
        {
          key: "collateralAssets",
          header: "Collateral asset",
          nowrap: true,
          width: widths.collateralAssets,
          padStart: showAccount ? "40px" : "50px",
        },
        {
          key: "ltv",
          header: "LTV",
          numeric: true,
          nowrap: true,
          width: widths.ltv,
        },
        {
          key: "marginCallLtv",
          header: "Margin call LTV",
          numeric: true,
          nowrap: true,
          width: widths.marginCallLtv,
        },
        {
          key: "liquidationLtv",
          header: "Liquidation LTV",
          numeric: true,
          nowrap: true,
          width: widths.liquidationLtv,
        },
        {
          key: "issues",
          header: "Issues",
          nowrap: true,
          padStart: showAccount ? "40px" : "50px",
        },
      ]}
      rows={items.map((item) => ({
        id: `${item.accountId}-${item.positionKey}`,
        platform: platformLabel(platforms.data?.items, item.platform),
        identityName: item.identityName,
        accountName: item.accountName,
        loanAssets: assetLines(item.loanAssets),
        loanAmounts: amountLines(item.loanAssets),
        collateralAssets: assetLines(item.collateralAssets),
        collateralAmounts: amountLines(item.collateralAssets),
        ltv: item.ltv == null ? "—" : formatPercent(item.ltv),
        marginCallLtv: item.marginCallLtv == null ? "—" : formatPercent(item.marginCallLtv),
        liquidationLtv: item.liquidationLtv == null ? "—" : formatPercent(item.liquidationLtv),
        issues: (
          <ObservedCell
            observedAt={item.reportObservedAt}
            freshness={item.freshness}
            issues={item.issues}
            name={`Loan ${item.positionKey}`}
            timezone={timezone}
          />
        ),
      }))}
      empty={
        loading ? (
          <TableEmptyState title="Loading loan positions..." />
        ) : (
          (empty ?? (
            <TableEmptyState
              title="No loan positions to display"
              help="Only positions reported by selected Loans accounts are shown."
            />
          ))
        )
      }
    />
  );
}
