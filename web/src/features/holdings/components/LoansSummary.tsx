import type { Completeness, Freshness, ReadContext } from "@/api";
import { formatCount } from "@/shared/lib/amount";
import { formatInstant } from "@/shared/lib/datetime";
import { platformLabel, usePlatforms } from "@/shared/lib/usePlatforms";
import { CompletenessBadge, FreshnessBadge } from "@/shared/ui/Badge";
import { HoverDetails } from "@/shared/ui/HoverDetails";
import { NumericText } from "@/shared/ui/NumericText";
import styles from "../styles.module.css";
import summaryStyles from "@/shared/styles/summary.module.css";

/** Loan positions have no comparable USD total; the summary is a count and data state. */
export function LoansSummary({
  context,
  total,
  platforms,
  completeness,
  freshness,
}: {
  context: ReadContext;
  total: number;
  platforms: string[];
  completeness: Completeness;
  freshness: Freshness;
}) {
  const catalog = usePlatforms();
  const labels = platforms.map((platform) => platformLabel(catalog.data?.items, platform));
  const platformText =
    labels.length === 0
      ? "No platforms"
      : `${formatCount(labels.length)} ${labels.length === 1 ? "platform" : "platforms"} · ${labels.join(", ")}`;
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
        <span className={styles.loanSummaryPlatforms}>{platformText}</span>
      </div>
      <div className={summaryStyles.end}>
        <div className={summaryStyles.meta}>
          <span>
            {context.evaluatedAt
              ? `Evaluated ${formatInstant(context.evaluatedAt, context.timezone)} · ${context.timezone}`
              : `Times in ${context.timezone}`}
          </span>
        </div>
        <HoverDetails
          name="Loans and LTV"
          preferredPlacement="below"
          label={<span className={styles.loanHelp}>How it works</span>}
        >
          <p>
            LTV is the current debt divided by the platform’s collateral value. Higher means less
            collateral buffer.
          </p>
          <p>
            Margin call LTV is the platform’s warning line. At or above it, the platform may ask you
            to add collateral or repay; it is not forced liquidation yet.
          </p>
          <p>
            Liquidation LTV is the platform’s forced-liquidation line. At or above it, the platform
            may sell collateral to repay the loan.
          </p>
          <p>
            These are reported values. Plutus never calculates them or compares them across
            platforms.
          </p>
        </HoverDetails>
      </div>
    </div>
  );
}
