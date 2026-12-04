import type { ReactNode } from "react";
import { ChevronDown, ChevronRight } from "lucide-react";
import type { ExposureRow, Platform } from "@/api";
import {
  formatCount,
  formatDecimal,
  formatPrice,
  formatUsd,
  isZeroDecimal,
} from "@/shared/lib/amount";
import { platformLabel } from "@/shared/lib/usePlatforms";
import { iconSize } from "@/shared/icons/iconSizes";
import { Badge } from "@/shared/ui/Badge";
import { DataTable, type DataColumn, type DataRow } from "@/shared/ui/DataTable";
import { HoverDetails } from "@/shared/ui/HoverDetails";
import { NumericText } from "@/shared/ui/NumericText";
import { ObservedCell } from "@/shared/ui/ObservedCell";
import { HoldingsFilterHeader, type HoldingsFilters } from "@/features/holdings/filters";
import { ExposureDetailRows } from "./ExposureDetailRows";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

export function ExposureBadges({
  row,
  showFreshness = false,
}: {
  row: ExposureRow;
  showFreshness?: boolean;
}) {
  return (
    <span className={styles.exposureBadges}>
      {row.state === "partial" ? <Badge tone="warn">Partial</Badge> : null}
      {row.state === "unknown" ? <Badge tone="warn">Unknown</Badge> : null}
      {row.state === "complete" && isZeroDecimal(row.netQuantity) ? (
        <Badge tone="neutral">Flat</Badge>
      ) : null}
      {showFreshness && row.freshness === "stale" ? <Badge tone="warn">Stale</Badge> : null}
    </span>
  );
}

function netCell(row: ExposureRow) {
  if (row.netQuantity == null) return <span className={shared.muted}>—</span>;
  return <NumericText>{formatDecimal(row.netQuantity)}</NumericText>;
}

function priceCell(row: ExposureRow, platforms?: Platform[]) {
  if (row.priceUsd == null) return <span className={shared.muted}>—</span>;
  const platform = platformLabel(platforms, row.priceSourcePlatform ?? "");
  const source = row.priceSource === "contract" ? "contract mark" : "spot";
  const symbol = row.priceSourceSymbol ?? row.canonicalAssetSymbol;
  return (
    <HoverDetails
      name={`${row.canonicalAssetSymbol} reference price`}
      label={<NumericText>{formatPrice(row.priceUsd)}</NumericText>}
    >
      <p>
        Reference price from {platform} {symbol} ({source}).
      </p>
      <p className={shared.muted}>Display-only; it is not a valuation or liquidation value.</p>
    </HoverDetails>
  );
}

function countCell(value: number, singular: string, plural: string, meta?: string) {
  const label = `${formatCount(value)} ${value === 1 ? singular : plural}${
    meta ? `, ${meta}` : ""
  }`;
  return (
    <span className={styles.exposureCount} title={label} aria-label={label}>
      {formatCount(value)}
    </span>
  );
}

function contributionIssues(row: ExposureRow, timezone?: string) {
  return (
    <ObservedCell
      freshness={row.freshness}
      issues={row.issues}
      name={row.canonicalAssetSymbol}
      timezone={timezone}
    />
  );
}

function toggleButton(
  row: ExposureRow,
  open: boolean,
  detailId: string,
  onToggle: (key: string) => void,
) {
  return (
    <button
      type="button"
      className={styles.exposureToggle}
      aria-expanded={open}
      aria-controls={open ? detailId : undefined}
      aria-label={`${open ? "Collapse" : "Expand"} ${row.canonicalAssetSymbol} contributions`}
      onClick={(event) => {
        event.stopPropagation();
        onToggle(row.canonicalAssetSymbol);
      }}
    >
      {open ? (
        <ChevronDown size={iconSize.sm} aria-hidden="true" />
      ) : (
        <ChevronRight size={iconSize.sm} aria-hidden="true" />
      )}
    </button>
  );
}

function endHeader(content: ReactNode) {
  return <div className={styles.exposureHeaderEnd}>{content}</div>;
}

function exposureColumns(filters?: HoldingsFilters): DataColumn[] {
  return [
    {
      key: "asset",
      header: "Asset",
      width: "150px",
      headerContent: filters ? (
        <HoldingsFilterHeader label="Asset" filterKey="symbol" filters={filters} />
      ) : undefined,
    },
    {
      key: "platformCount",
      header: "Platform",
      width: "95px",
      headerContent: filters
        ? endHeader(
            <HoldingsFilterHeader label="Platform" filterKey="platform" filters={filters} />,
          )
        : undefined,
    },
    {
      key: "identityCount",
      header: "Identity",
      width: "115px",
      headerContent: filters
        ? endHeader(
            <HoldingsFilterHeader label="Identity" filterKey="identityId" filters={filters} />,
          )
        : undefined,
    },
    {
      key: "accountCount",
      header: "Account",
      width: "130px",
      headerContent: endHeader("Account"),
    },
    { key: "net", header: "Net exposure", numeric: true, width: "120px" },
    { key: "price", header: "Price (USD)", numeric: true, width: "130px" },
    { key: "value", header: "Value (USD)", numeric: true, width: "130px" },
    { key: "issues", header: "Issues", nowrap: true, width: "110px" },
  ];
}

export function ExposureTable({
  rows,
  platforms,
  filters,
  timezone,
  cycleId,
  platform,
  identityId,
  openKey,
  detailId,
  onToggle,
  empty,
  busy,
}: {
  rows: ExposureRow[];
  platforms?: Platform[];
  filters?: HoldingsFilters;
  timezone?: string;
  cycleId: string;
  platform?: string;
  identityId?: string;
  openKey: string | null;
  detailId: string;
  onToggle: (key: string) => void;
  empty: ReactNode;
  busy?: boolean;
}) {
  return (
    <DataTable
      caption="Portfolio exposure by canonical asset"
      columns={exposureColumns(filters)}
      tableLayout="auto"
      tableMinWidth="980px"
      busy={busy}
      rows={rows.map((row): DataRow => {
        const open = openKey === row.canonicalAssetSymbol;
        const rowDetailId = `${detailId}-${row.canonicalAssetSymbol}`;
        const unknown =
          row.unknownAccountCount > 0
            ? `${formatCount(row.unknownAccountCount)} unknown`
            : undefined;
        return {
          id: row.canonicalAssetSymbol,
          asset: (
            <span className={styles.exposureAsset}>
              {toggleButton(row, open, rowDetailId, onToggle)}
              <span>{row.canonicalAssetSymbol}</span>
              <ExposureBadges row={row} />
            </span>
          ),
          platformCount: countCell(row.platformCount, "platform", "platforms"),
          identityCount: countCell(row.identityCount, "identity", "identities"),
          accountCount: countCell(row.accountCount, "account", "accounts", unknown),
          net: netCell(row),
          price: priceCell(row, platforms),
          value:
            row.valueUsd == null ? (
              <span className={shared.muted}>—</span>
            ) : (
              formatUsd(row.valueUsd)
            ),
          issues: contributionIssues(row, timezone),
        };
      })}
      openKey={openKey ?? undefined}
      detailId={openKey ? `${detailId}-${openKey}` : undefined}
      renderDetailRows={(dataRow, rowDetailId) => {
        const row = rows.find((item) => item.canonicalAssetSymbol === dataRow.id);
        return row ? (
          <ExposureDetailRows
            symbol={row.canonicalAssetSymbol}
            cycleId={cycleId}
            priceUsd={row.priceUsd}
            platform={platform}
            identityId={identityId}
            timezone={timezone}
            detailId={rowDetailId}
          />
        ) : null;
      }}
      onRowClick={onToggle}
      rowClassName={(row) =>
        `${styles.exposureSummaryRow}${row.id === openKey ? ` ${shared.openRow}` : ""}`
      }
      empty={empty}
    />
  );
}
