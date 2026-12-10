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
 * Loan table column widths as a share of the table. An amount column stays as
 * narrow as its own label allows, so it starts at the table's left edge yet sits
 * close to its asset; the two amount labels are stacked because
 * `Collateral amount` on one line would push the pairs apart. The remaining
 * width gives every other gap one shared size, and `Issues` starts where the
 * balances table starts it. Holdings adds three account columns, so it carries
 * its own set; re-derive both when the column set changes.
 */
const DETAIL_WIDTHS = {
  loanAmounts: "9.47%",
  loanAssets: "15.65%",
  collateralAmounts: "7.34%",
  collateralAssets: "10.29%",
  ltv: "8.81%",
  marginCallLtv: "14.62%",
  liquidationLtv: "14.62%",
  issues: "19.17%",
} as const;

const ACCOUNT_WIDTHS = {
  loanAmounts: "9.47%",
  loanAssets: "11.48%",
  collateralAmounts: "7.34%",
  collateralAssets: "10.29%",
  ltv: "4.64%",
  marginCallLtv: "10.44%",
  liquidationLtv: "10.44%",
  issues: "11.63%",
} as const;

/** A two-line column label; the space between the words keeps the plain name. */
function stackedHeader(first: string, second: string): ReactNode {
  return (
    <span className={styles.loanStackedHeader}>
      <span>{first}</span> <span>{second}</span>
    </span>
  );
}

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
  return (
    <DataTable
      caption="Loan positions"
      columns={[
        ...(showAccount ? holdingsAccountColumns(filters) : []),
        ...(showAccount
          ? [{ key: "accountName", header: "Account", nowrap: true, width: "100px" }]
          : []),
        {
          key: "loanAmounts",
          header: "Loan amount",
          headerContent: stackedHeader("Loan", "amount"),
          numeric: true,
          align: "start",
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
        },
        {
          key: "collateralAmounts",
          header: "Collateral amount",
          headerContent: stackedHeader("Collateral", "amount"),
          numeric: true,
          align: "start",
          nowrap: true,
          width: widths.collateralAmounts,
        },
        {
          key: "collateralAssets",
          header: "Collateral asset",
          nowrap: true,
          width: widths.collateralAssets,
        },
        { key: "ltv", header: "LTV", numeric: true, nowrap: true, width: widths.ltv },
        {
          key: "marginCallLtv",
          header: "Margin call LTV",
          numeric: true,
          nowrap: true,
          width: widths.marginCallLtv,
        },
        {
          key: "liquidationLtv",
          header: "Liq. LTV",
          numeric: true,
          nowrap: true,
          width: widths.liquidationLtv,
        },
        {
          key: "issues",
          header: "Issues",
          nowrap: true,
          width: widths.issues,
          // Balances starts `Issues` at 91% of its width plus the cell padding.
          padStart: showAccount ? "7.21%" : "11.24%",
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
