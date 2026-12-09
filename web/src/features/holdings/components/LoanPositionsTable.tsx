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
  return (
    <DataTable
      caption="Loan positions"
      columns={[
        ...(showAccount ? holdingsAccountColumns(filters) : []),
        ...(showAccount
          ? [{ key: "accountName", header: "Account", nowrap: true, width: "100px" }]
          : []),
        {
          key: "loanAssets",
          header: "Loan asset",
          nowrap: true,
          width: "100px",
          headerContent: filters ? (
            <HoldingsFilterHeader label="Loan asset" filterKey="symbol" filters={filters} />
          ) : undefined,
        },
        { key: "loanAmounts", header: "Loan amount", numeric: true, nowrap: true, width: "112px" },
        { key: "collateralAssets", header: "Collateral asset", nowrap: true, width: "112px" },
        {
          key: "collateralAmounts",
          header: "Collateral amount",
          numeric: true,
          nowrap: true,
          width: "126px",
        },
        { key: "ltv", header: "LTV", numeric: true, nowrap: true, width: "86px" },
        {
          key: "marginCallLtv",
          header: "Margin call LTV",
          numeric: true,
          nowrap: true,
          width: "112px",
        },
        { key: "liquidationLtv", header: "Liq. LTV", numeric: true, nowrap: true, width: "96px" },
        { key: "issues", header: "Issues", nowrap: true, width: "100px" },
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
