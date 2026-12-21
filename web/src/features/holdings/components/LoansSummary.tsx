import type { Completeness, Freshness, ReadContext } from "@/api";
import { formatCount } from "@/shared/lib/amount";
import { formatInstant } from "@/shared/lib/datetime";
import { CompletenessBadge, FreshnessBadge } from "@/shared/ui/Badge";
import { NumericText } from "@/shared/ui/NumericText";
import styles from "../styles.module.css";
import summaryStyles from "@/shared/styles/summary.module.css";

/** Loan positions have no comparable USD total; the summary is a count and data state. */
export function LoansSummary({
  context,
  total,
  completeness,
  freshness,
}: {
  context: ReadContext;
  total: number;
  completeness: Completeness;
  freshness: Freshness;
}) {
  return (
    <div className={summaryStyles.bar}>
      <div className={styles.holdingsSummaryMain}>
        <div className={styles.holdingsSummaryAmount}>
          <span className={styles.holdingsSummaryValue}>
            <NumericText>{formatCount(total)}</NumericText>
          </span>
          <span className={summaryStyles.label}>Loan positions</span>
          <CompletenessBadge value={completeness} />
          <FreshnessBadge value={freshness} />
        </div>
      </div>
      <div className={summaryStyles.end}>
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
