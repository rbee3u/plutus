import { AlertTriangle, Info } from "lucide-react";
import type { ExposureCoverage, ExposureSummary, ReadContext } from "@/api";
import { formatCount, formatSignedUsd, formatUsd, parseDecimal } from "@/shared/lib/amount";
import { formatInstant } from "@/shared/lib/datetime";
import { iconSize } from "@/shared/icons/iconSizes";
import { Badge, CompletenessBadge, FreshnessBadge } from "@/shared/ui/Badge";
import { HoverDetails } from "@/shared/ui/HoverDetails";
import { NumericText } from "@/shared/ui/NumericText";
import shared from "@/shared/styles/page.module.css";
import summaryStyles from "@/shared/styles/summary.module.css";
import styles from "@/features/risk/styles.module.css";

function plural(count: number, singular: string, pluralForm: string) {
  return `${formatCount(count)} ${count === 1 ? singular : pluralForm}`;
}

function symbolList(symbols: string[], limit?: number) {
  const shown = limit == null ? symbols : symbols.slice(0, limit);
  const suffix = limit != null && symbols.length > limit ? `, +${symbols.length - limit} more` : "";
  return `${shown.join(", ")}${suffix}`;
}

function valueReasons(summary: ExposureSummary, coverage: ExposureCoverage) {
  const reasons: string[] = [];
  if (summary.unpricedAssetCount > 0) {
    reasons.push(
      `${plural(summary.unpricedAssetCount, "asset", "assets")} without a USD value (${symbolList(
        summary.unpricedAssetSymbols,
        3,
      )})`,
    );
  }
  if (summary.partialCount > 0) {
    reasons.push(plural(summary.partialCount, "partial row", "partial rows"));
  }
  if (coverage.missingAccountCount > 0) {
    reasons.push(`${plural(coverage.missingAccountCount, "account", "accounts")} missing`);
  }
  if (coverage.unattributedPositionCount > 0) {
    reasons.push(
      `${plural(coverage.unattributedPositionCount, "position", "positions")} unattributed`,
    );
  }
  return reasons;
}

function valueNoteExplanation(summary: ExposureSummary, coverage: ExposureCoverage) {
  const causes: string[] = [];
  if (summary.unpricedAssetCount > 0) causes.push("unpriced rows");
  if (summary.partialCount > 0) causes.push("partial rows");
  if (coverage.missingAccountCount > 0) causes.push("missing accounts");
  if (coverage.unattributedPositionCount > 0) causes.push("unattributed positions");
  if (causes.length === 0) return null;
  const list =
    causes.length === 1
      ? causes[0]
      : causes.length === 2
        ? `${causes[0]} and ${causes[1]}`
        : `${causes.slice(0, -1).join(", ")}, and ${causes[causes.length - 1]}`;
  const sentence = `${list} leave totals incomplete; known inputs are still summed.`;
  return sentence.charAt(0).toUpperCase() + sentence.slice(1);
}

function ExposureValue({ value }: { value: string | null }) {
  if (value == null) {
    return (
      <span className={shared.muted}>
        <span aria-hidden="true">—</span>
        <span className={shared.srOnly}>Unknown</span>
      </span>
    );
  }
  return <NumericText>{formatUsd(value)}</NumericText>;
}

/** Holding PnL keeps its sign and uses the app's profit and loss colors. */
function HoldingPnlValue({ value }: { value: string | null }) {
  if (value == null) {
    return (
      <span className={shared.muted}>
        <span aria-hidden="true">—</span>
        <span className={shared.srOnly}>Unknown</span>
      </span>
    );
  }
  const parsed = parseDecimal(value);
  const className = parsed?.gt(0)
    ? shared.pnlPositive
    : parsed?.lt(0)
      ? shared.pnlNegative
      : shared.pnlNeutral;
  return (
    <span className={className}>
      <NumericText>{formatSignedUsd(value)}</NumericText>
    </span>
  );
}

function ValueNote({
  summary,
  coverage,
}: {
  summary: ExposureSummary;
  coverage: ExposureCoverage;
}) {
  const reasons = valueReasons(summary, coverage);
  if (reasons.length === 0) return null;
  const explanation = valueNoteExplanation(summary, coverage);
  if (!explanation) return null;
  const text = `Gross USD value is partial · ${reasons.join(" · ")}`;
  return (
    <HoverDetails
      className={styles.exposureValueNote}
      label={
        <>
          <AlertTriangle size={iconSize.sm} aria-hidden="true" />
          <span>{text}</span>
        </>
      }
      name={`Gross USD value details: ${explanation}`}
      preferredPlacement="below"
    >
      <p>{explanation}</p>
    </HoverDetails>
  );
}

/** Portfolio-level counts, the gross USD composition, and the holding PnL estimate. */
export function ExposureSummaryBar({
  context,
  summary,
  coverage,
  filtered,
}: {
  context: ReadContext;
  summary: ExposureSummary;
  coverage: ExposureCoverage;
  filtered: boolean;
}) {
  const counts = [
    `${formatCount(summary.assetCount)} ${summary.assetCount === 1 ? "asset" : "assets"}`,
  ];
  if (summary.longCount > 0) counts.push(`${formatCount(summary.longCount)} long`);
  if (summary.shortCount > 0) counts.push(`${formatCount(summary.shortCount)} short`);
  if (summary.flatCount > 0) counts.push(`${formatCount(summary.flatCount)} flat`);
  return (
    <div className={`${summaryStyles.bar} ${summaryStyles.grid}`}>
      <div className={styles.exposureSummaryMain}>
        <div className={styles.exposureSummaryHead}>
          <span className={summaryStyles.label}>
            {filtered ? "FILTERED GROSS EXPOSURE" : "PORTFOLIO GROSS EXPOSURE"}
          </span>
          <span className={styles.exposureSummaryCounts}>{counts.join(" · ")}</span>
          {summary.partialCount > 0 ? (
            <Badge tone="warn">{formatCount(summary.partialCount)} partial</Badge>
          ) : null}
          {summary.unknownCount > 0 ? (
            <Badge tone="warn">{formatCount(summary.unknownCount)} unknown</Badge>
          ) : null}
          <CompletenessBadge value={summary.completeness} />
          <FreshnessBadge value={summary.freshness} />
        </div>
        <dl className={styles.exposureValues}>
          <div>
            <dt>Stablecoins</dt>
            <dd>
              <ExposureValue value={summary.stablecoinValueUsd} />
            </dd>
          </div>
          <div>
            <dt>Non-stablecoins</dt>
            <dd>
              <ExposureValue value={summary.nonStablecoinValueUsd} />
            </dd>
          </div>
          <div>
            <dt>Total</dt>
            <dd className={styles.exposureValueTotal}>
              <ExposureValue value={summary.totalValueUsd} />
            </dd>
          </div>
          <div className={styles.exposureValuePnl}>
            <dt>
              <HoverDetails
                name="Holding PnL definition"
                preferredPlacement="below"
                label={
                  <span className={styles.exposureValueLabel}>
                    Holding PnL
                    <Info size={iconSize.xs} aria-hidden="true" />
                  </span>
                }
              >
                <p>(Current price − Average cost) × Net exposure</p>
              </HoverDetails>
            </dt>
            <dd>
              <HoldingPnlValue value={summary.totalHoldingPnlUsd} />
            </dd>
          </div>
        </dl>
        <ValueNote summary={summary} coverage={coverage} />
      </div>
      <div className={`${summaryStyles.end} ${styles.exposureSummaryEnd}`}>
        <div className={summaryStyles.meta}>
          <span>
            {context.evaluatedAt
              ? `Evaluated ${formatInstant(context.evaluatedAt, context.timezone)} · ${context.timezone}`
              : `Times in ${context.timezone}`}
          </span>
        </div>
      </div>
    </div>
  );
}
