import type { ReactNode } from "react";
import { getExposureDetail, keys } from "@/api";
import type { ExposureContribution, ExposureDetail } from "@/api";
import { formatDecimal, formatUsd, parseDecimal } from "@/shared/lib/amount";
import { formatInstant } from "@/shared/lib/datetime";
import { usePortfolioQuery } from "@/shared/lib/usePortfolioQuery";
import { Badge } from "@/shared/ui/Badge";
import { HoverDetails } from "@/shared/ui/HoverDetails";
import { NumericText } from "@/shared/ui/NumericText";
import { QueryRecovery } from "@/shared/ui/QueryRecovery";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

const COLUMN_COUNT = 10;

function contributionState(c: ExposureContribution, timezone?: string) {
  if (c.state === "unknown") {
    return (
      <HoverDetails
        label={<Badge tone="warn">Unknown</Badge>}
        name={`Unknown ${c.assetSymbol} contribution`}
      >
        {c.issues.length > 0 ? (
          c.issues.map((issue, index) => <p key={`${issue.code}-${index}`}>{issue.detail}</p>)
        ) : (
          <p>The contribution cannot be determined from the retained report.</p>
        )}
      </HoverDetails>
    );
  }
  if (c.freshness === "stale") {
    return (
      <HoverDetails
        label={<Badge tone="warn">Stale</Badge>}
        name={`Stale ${c.assetSymbol} contribution`}
      >
        <p>An earlier successful account report is carried forward.</p>
        {c.reportObservedAt ? (
          <p className={shared.cellMeta}>Observed {formatInstant(c.reportObservedAt, timezone)}</p>
        ) : null}
      </HoverDetails>
    );
  }
  if (c.issues.length > 0) {
    return (
      <HoverDetails
        label={<Badge tone="warn">Issue</Badge>}
        name={`${c.assetSymbol} contribution issues`}
      >
        {c.issues.map((issue, index) => (
          <p key={`${issue.code}-${index}`}>{issue.detail}</p>
        ))}
      </HoverDetails>
    );
  }
  return <span className={shared.muted}>—</span>;
}

function contributionValue(c: ExposureContribution, priceUsd?: string | null): string | null {
  const quantity = parseDecimal(c.quantity);
  if (!quantity) return null;
  if (quantity.isZero()) return "0";
  const price = parseDecimal(priceUsd);
  if (!price) return null;
  return quantity.times(price).toString();
}

function contributionIssues(c: ExposureContribution, timezone?: string) {
  const state = contributionState(c, timezone);
  if (!c.contractOnly) return state;
  const hasState = c.state !== "complete" || c.freshness === "stale" || c.issues.length > 0;
  return (
    <span className={styles.exposureDetailIssues}>
      <HoverDetails
        label={<Badge tone="neutral">Contract only</Badge>}
        name={`${c.assetSymbol} contract-only contribution`}
      >
        <p>
          This account has no spot balance for the asset; the contribution comes from an open
          contract.
        </p>
      </HoverDetails>
      {hasState ? state : null}
    </span>
  );
}

function StateRow({ detailId, children }: { detailId?: string; children: ReactNode }) {
  return (
    <tr id={detailId} className={`${styles.exposureDetailRow} ${styles.exposureDetailRowFirst}`}>
      <td colSpan={COLUMN_COUNT} className={styles.exposureDetailState}>
        {children}
      </td>
    </tr>
  );
}

/**
 * The expanded account contributions for one asset. It returns table rows, not
 * a nested table: the summary row and every contribution share the same header
 * and column widths.
 */
export function ExposureDetailRows({
  symbol,
  cycleId,
  priceUsd,
  platform,
  identityId,
  timezone,
  detailId,
}: {
  symbol: string;
  cycleId: string;
  priceUsd?: string | null;
  platform?: string;
  identityId?: string;
  timezone?: string;
  detailId?: string;
}) {
  const query = usePortfolioQuery<ExposureDetail>({
    key: (userId, portfolioId) =>
      keys.exposureDetail(userId, portfolioId, symbol, platform, identityId, cycleId),
    ready: Boolean(cycleId),
    load: (portfolioId) =>
      getExposureDetail({
        path: { portfolioId, canonicalAssetSymbol: symbol },
        query: {
          platform: platform || undefined,
          identityId: identityId || undefined,
          cycleId,
        },
      }),
  });

  if (query.isPending) {
    return (
      <StateRow detailId={detailId}>
        <span className={shared.muted}>Loading contributions…</span>
      </StateRow>
    );
  }
  if (query.isError && !query.data) {
    return (
      <StateRow detailId={detailId}>
        <QueryRecovery query={query} fallback="Contributions could not be loaded." />
      </StateRow>
    );
  }
  const detail = query.data;
  if (!detail || detail.contributions.length === 0) {
    return (
      <StateRow detailId={detailId}>
        <span className={shared.muted}>No contributions are available for this asset.</span>
      </StateRow>
    );
  }

  return (
    <>
      {detail.contributions.map((c, index) => {
        const value = contributionValue(c, priceUsd);
        return (
          <tr
            key={`${c.accountId}-${c.assetSymbol}`}
            id={index === 0 ? detailId : undefined}
            className={`${styles.exposureDetailRow} ${
              index === 0 ? styles.exposureDetailRowFirst : ""
            }`}
          >
            <td className={styles.exposureDetailBlank} />
            <td className={styles.exposureDetailEnd}>{c.platformLabel}</td>
            <td className={styles.exposureDetailEnd}>{c.identityName}</td>
            <td className={styles.exposureDetailEnd}>{c.accountName}</td>
            <td className={styles.exposureDetailNum}>
              {c.quantity == null ? (
                <span className={shared.muted}>—</span>
              ) : (
                <NumericText>{formatDecimal(c.quantity)}</NumericText>
              )}
            </td>
            <td className={styles.exposureDetailBlank} />
            <td className={styles.exposureDetailNum}>
              {value == null ? <span className={shared.muted}>—</span> : formatUsd(value)}
            </td>
            <td className={styles.exposureDetailBlank} />
            <td className={styles.exposureDetailBlank} />
            <td>{contributionIssues(c, timezone)}</td>
          </tr>
        );
      })}
    </>
  );
}
