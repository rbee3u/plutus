import { useState, type ReactNode } from "react";
import { ChevronDown, ChevronRight, Info } from "lucide-react";
import type { ExposureRow, Platform } from "@/api";
import {
  formatCount,
  formatDecimal,
  formatPrice,
  formatSignedUsd,
  formatUsd,
  isZeroDecimal,
  parseDecimal,
} from "@/shared/lib/amount";
import { platformLabel } from "@/shared/lib/usePlatforms";
import { iconSize } from "@/shared/icons/iconSizes";
import { Badge } from "@/shared/ui/Badge";
import { DataTable, type DataColumn, type DataRow } from "@/shared/ui/DataTable";
import { HoverDetails } from "@/shared/ui/HoverDetails";
import { NumericText } from "@/shared/ui/NumericText";
import { ObservedCell } from "@/shared/ui/ObservedCell";
import { HoldingsFilterHeader, type HoldingsFilters } from "@/features/holdings/filters";
import { AverageCostCell } from "./AverageCostCell";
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

function holdingPnlCell(row: ExposureRow) {
  if (row.holdingPnlUsd == null) return <span className={shared.muted}>—</span>;
  const parsed = parseDecimal(row.holdingPnlUsd);
  if (!parsed) return <span className={shared.muted}>—</span>;
  const className = parsed.gt(0)
    ? shared.pnlPositive
    : parsed.lt(0)
      ? shared.pnlNegative
      : shared.pnlNeutral;
  return (
    <span className={className}>
      <NumericText>{formatSignedUsd(row.holdingPnlUsd)}</NumericText>
    </span>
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

function definitionHeader(label: string, name: string, content: ReactNode) {
  return (
    <HoverDetails
      name={name}
      label={
        <span className={styles.exposureHeaderLabel}>
          {label}
          <Info size={iconSize.xs} aria-hidden="true" />
        </span>
      }
      preferredPlacement="below"
    >
      {content}
    </HoverDetails>
  );
}

function exposureColumns(filters?: HoldingsFilters): DataColumn[] {
  return [
    {
      key: "asset",
      header: "Asset",
      width: "146px",
      headerContent: filters ? (
        <HoldingsFilterHeader label="Asset" filterKey="symbol" filters={filters} />
      ) : undefined,
    },
    {
      key: "platformCount",
      header: "Platform",
      width: "84px",
      headerContent: filters
        ? endHeader(
            <HoldingsFilterHeader label="Platform" filterKey="platform" filters={filters} />,
          )
        : undefined,
    },
    {
      key: "identityCount",
      header: "Identity",
      width: "104px",
      headerContent: filters
        ? endHeader(
            <HoldingsFilterHeader label="Identity" filterKey="identityId" filters={filters} />,
          )
        : undefined,
    },
    {
      key: "accountCount",
      header: "Account",
      width: "116px",
      headerContent: endHeader("Account"),
    },
    { key: "net", header: "Net exposure", numeric: true, width: "112px" },
    { key: "price", header: "Price (USD)", numeric: true, width: "106px" },
    { key: "value", header: "Value (USD)", numeric: true, width: "116px" },
    {
      key: "averageCost",
      header: "Average cost (USD)",
      numeric: true,
      width: "132px",
      headerContent: endHeader(
        definitionHeader(
          "Average cost (USD)",
          "Average cost definition",
          <>
            <p>Average purchase price per unit, entered by hand and saved for this portfolio.</p>
            <p>It only estimates Holding PnL. Empty shows — and leaves the asset out.</p>
          </>,
        ),
      ),
    },
    {
      key: "holdingPnl",
      header: "Holding PnL (USD)",
      numeric: true,
      width: "120px",
      headerContent: endHeader(
        definitionHeader(
          "Holding PnL (USD)",
          "Holding PnL definition",
          <>
            <p>
              (Current price − Average cost) × Net exposure. A short position gains when the price
              falls.
            </p>
            <p>An estimate: fees, funding, and realized profit are not included.</p>
          </>,
        ),
      ),
    },
    { key: "issues", header: "Issues", nowrap: true, width: "92px" },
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
  onSaveAverageCost,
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
  onSaveAverageCost: (symbol: string, value: string | null) => Promise<void>;
  empty: ReactNode;
  busy?: boolean;
}) {
  const [editingSymbol, setEditingSymbol] = useState<string | null>(null);
  const closeEditing = (symbol: string) =>
    setEditingSymbol((current) => (current === symbol ? null : current));

  return (
    <DataTable
      caption="Portfolio exposure by canonical asset"
      columns={exposureColumns(filters)}
      tableLayout="auto"
      tableMinWidth="1128px"
      stickyFirstColumn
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
          averageCost: (
            <AverageCostCell
              symbol={row.canonicalAssetSymbol}
              value={row.averageCostUsd}
              editing={editingSymbol === row.canonicalAssetSymbol}
              onEdit={() => setEditingSymbol(row.canonicalAssetSymbol)}
              onCloseEdit={() => closeEditing(row.canonicalAssetSymbol)}
              onSave={onSaveAverageCost}
            />
          ),
          holdingPnl: holdingPnlCell(row),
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
