import { TriangleAlert } from "lucide-react";
import type {
  AccountValuation,
  Issue,
  NullableDecimal,
  RiskFactor,
  RiskLevel,
  RiskMetric,
} from "@/api";
import {
  formatAmount,
  formatDecimal,
  formatLeverage,
  formatPercent,
  formatRatio,
  formatUsd,
} from "@/shared/lib/amount";
import { formatInstant } from "@/shared/lib/datetime";
import { shortId } from "@/shared/lib/id";
import { iconSize } from "@/shared/icons/iconSizes";
import { capitalize, issueLabel, NO_ACCOUNT_REPORT } from "@/shared/lib/text";
import { isAccountReportMissing } from "@/shared/lib/valuationRows";
import { AccountHealthBadges, Badge } from "@/shared/ui/Badge";
import { DataTable } from "@/shared/ui/DataTable";
import { IssueList } from "@/shared/ui/IssueList";
import { NumericText } from "@/shared/ui/NumericText";
import { QueryRecovery } from "@/shared/ui/QueryRecovery";
import type { ManualTarget } from "../dialogs/manual";
import { useAccountReport } from "../hooks/useAccountReport";
import { BalancesTable } from "./BalancesTable";
import { DualPositionsTable } from "./DualPositionsTable";
import { EarnPositionsTable } from "./EarnPositionsTable";
import { LoanPositionsTable } from "./LoanPositionsTable";
import { POSITION_COLUMNS, positionRow } from "./PositionsTable";
import styles from "@/features/holdings/styles.module.css";
import shared from "@/shared/styles/page.module.css";

/** One account's account report at the displayed valuation point: metrics, balances, and positions. */
export function AccountDetail({
  portfolioId,
  account,
  cycleId,
  timezone,
  onManual,
  historical = false,
}: {
  portfolioId: string;
  account: AccountValuation;
  cycleId: string;
  timezone?: string;
  onManual?: (target: ManualTarget) => void;
  /**
   * Read the account at the displayed point without current manual overlays or
   * current selection, connection, and archive labels that are not point facts.
   */
  historical?: boolean;
}) {
  const { report, isManual, isDual, isEarn, isLoans } = useAccountReport(
    portfolioId,
    account,
    cycleId,
    !historical,
  );
  const missingReport = isAccountReportMissing(account);
  const balanceIssues = report.data?.issues.filter(
    (issue) =>
      issue.omittedBalance ||
      issue.code === "missing" ||
      issue.code === "stale" ||
      issue.code === "outside_boundary",
  );
  const productIssues =
    isEarn || isDual || isLoans
      ? report.data?.issues
      : report.data?.issues.filter((issue) => !issue.omittedBalance);
  const showEarn =
    isEarn &&
    (!report.isSuccess ||
      (report.data?.earnPositions.length ?? 0) > 0 ||
      (productIssues?.length ?? 0) > 0 ||
      report.isError);
  const showDual =
    isDual &&
    (!report.isSuccess ||
      (report.data?.dualPositions.length ?? 0) > 0 ||
      (productIssues?.length ?? 0) > 0 ||
      report.isError);
  const showLoans =
    isLoans &&
    (!report.isSuccess ||
      (report.data?.loans.length ?? 0) > 0 ||
      (productIssues?.length ?? 0) > 0 ||
      report.isError);
  const showFutures =
    !isDual &&
    !isEarn &&
    !isLoans &&
    !isManual &&
    (!report.isSuccess ||
      (report.data?.positions.length ?? 0) > 0 ||
      (productIssues?.length ?? 0) > 0 ||
      report.isError);

  return (
    <div className={styles.accountDetail}>
      <QueryRecovery query={report} fallback="The account report could not be loaded." />
      <AccountMetrics account={account} />
      {!isManual || account.reportId ? (
        <AccountFeedback
          account={account}
          timezone={timezone}
          missingReport={missingReport}
          historical={historical}
        />
      ) : null}
      <section className={styles.accountDetail} aria-label="Balances">
        <BalancesTable
          account={account}
          data={report.data}
          isPending={report.isPending}
          isError={report.isError}
          timezone={timezone}
          onManual={onManual}
          missingReport={missingReport}
        />
        <HoldingIssues issues={balanceIssues} timezone={timezone} />
      </section>
      {showLoans ? (
        <section className={styles.accountDetail} aria-label="Loans">
          <h3 className={styles.accountSectionTitle}>Loans</h3>
          <LoanPositionsTable
            items={report.data?.loans ?? []}
            timezone={timezone}
            loading={report.isPending}
            empty={
              missingReport
                ? NO_ACCOUNT_REPORT
                : report.isError
                  ? "Loans could not be loaded. Retry above."
                  : "No open loans in this account report."
            }
          />
          <HoldingIssues issues={productIssues} timezone={timezone} />
        </section>
      ) : null}
      {showEarn ? (
        <section className={styles.accountDetail} aria-label="Earn">
          <h3 className={styles.accountSectionTitle}>Earn</h3>
          <EarnPositionsTable
            items={report.data?.earnPositions ?? []}
            timezone={report.data?.context.timezone}
            loading={report.isPending}
            empty={
              report.isError
                ? "Earn positions could not be loaded. Retry above."
                : missingReport
                  ? NO_ACCOUNT_REPORT
                  : undefined
            }
          />
          <HoldingIssues issues={productIssues} timezone={timezone} />
        </section>
      ) : null}
      {showDual ? (
        <section className={styles.accountDetail} aria-label="Dual investment">
          <h3 className={styles.accountSectionTitle}>Dual investment</h3>
          {report.isError && !report.data ? (
            <p className={shared.muted}>Dual investment could not be loaded. Retry above.</p>
          ) : (
            <DualPositionsTable
              items={report.data?.dualPositions ?? []}
              timezone={report.data?.context.timezone}
              loading={report.isPending}
              empty={missingReport ? NO_ACCOUNT_REPORT : undefined}
            />
          )}
          <HoldingIssues issues={productIssues} timezone={timezone} />
        </section>
      ) : null}
      {showFutures ? (
        <section className={styles.accountDetail} aria-label="Futures">
          <h3 className={styles.accountSectionTitle}>Futures</h3>
          <DataTable
            caption={`Positions of ${account.accountName}`}
            columns={POSITION_COLUMNS}
            rows={(report.data?.positions ?? []).map((item) =>
              positionRow(item, report.data?.context.timezone, historical),
            )}
            empty={
              report.isPending
                ? "Loading positions."
                : report.isError && !report.data
                  ? "Futures could not be loaded. Retry above."
                  : missingReport
                    ? NO_ACCOUNT_REPORT
                    : "No open positions in this account report."
            }
          />
          <HoldingIssues issues={productIssues} timezone={timezone} />
        </section>
      ) : null}
      <details className={shared.reportDetails}>
        <summary>Report details</summary>
        <dl className={shared.metaList}>
          <div>
            <dt>Account report</dt>
            <dd title={account.reportId ?? undefined}>{shortId(account.reportId)}</dd>
          </div>
          <div>
            <dt>Valuation method</dt>
            <dd>{capitalize(account.method)}</dd>
          </div>
          <div>
            <dt>Report observed</dt>
            <dd>{formatInstant(account.reportObservedAt, timezone)}</dd>
          </div>
        </dl>
        <p className={shared.muted}>
          {account.method === "reported"
            ? "Account value uses equity reported by the platform."
            : account.method === "calculated"
              ? "Account value is calculated from balance equity and prices."
              : "Account value is unknown because no compatible successful account report is available."}
        </p>
      </details>
    </div>
  );
}

function HoldingIssues({ issues, timezone }: { issues?: Issue[]; timezone?: string }) {
  if (!issues?.length) return null;
  return (
    <>
      <h4 className={styles.accountSectionTitle}>Issues</h4>
      <IssueList issues={issues} timezone={timezone} />
    </>
  );
}

function AccountMetrics({ account }: { account: AccountValuation }) {
  const figures: {
    label: string;
    value: NullableDecimal | undefined;
    format: (value: NullableDecimal | undefined) => string;
    metric?: RiskMetric;
  }[] = [
    { label: "Equity", value: account.reportedEquityUsd, format: formatAmount },
    {
      label: "Adjusted equity",
      value: account.adjustedEquityUsd,
      format: formatAmount,
      metric: "ADJUSTED_EQUITY",
    },
    {
      label: "Available equity",
      value: account.availableEquityUsd,
      format: formatAmount,
    },
    {
      label: "IMR",
      value: account.initialMarginRatio,
      format: formatRatio,
    },
    {
      label: "MMR",
      value: account.maintenanceMarginRatio,
      format: formatRatio,
      metric: "MAINTENANCE_MARGIN_RATIO",
    },
    {
      label: marginRatioLabel(account),
      value: account.marginRatio,
      format: formatRatio,
    },
    {
      label: "Real leverage",
      value: account.realLeverage,
      format: formatLeverage,
      metric: "REAL_LEVERAGE",
    },
  ];
  const reported = figures.filter((figure) => figure.value != null);
  const risk = riskLineFor(account);
  if (reported.length === 0 && !risk) return null;
  return (
    <>
      {reported.length > 0 ? (
        <div className={styles.accountMetricsBar}>
          {reported.map((figure) => {
            const level = figure.metric
              ? riskFactorLevel(account.riskFactors, figure.metric)
              : null;
            const danger = level === "HIGH";
            const warning = level === "MEDIUM";
            const tone = danger
              ? ` ${styles.accountMetricChipDanger}`
              : warning
                ? ` ${styles.accountMetricChipWarn}`
                : "";
            return (
              <div
                key={figure.label}
                className={`${styles.accountMetricChip}${tone}`}
                data-risk-level={level ?? undefined}
              >
                {danger || warning ? <TriangleAlert size={iconSize.xs} aria-hidden="true" /> : null}
                <span className={styles.accountMetricLabel}>{figure.label}</span>
                <span className={styles.accountMetricValue}>
                  <NumericText>{figure.format(figure.value)}</NumericText>
                </span>
              </div>
            );
          })}
        </div>
      ) : null}
      {risk ? (
        <p
          className={`${styles.riskLine} ${
            risk.level === "HIGH" ? styles.riskLineDanger : styles.riskLineWarn
          }`}
        >
          <TriangleAlert size={iconSize.xs} aria-hidden="true" />
          <span>
            <strong>{risk.title}</strong> · {risk.details}. {risk.action}
          </span>
        </p>
      ) : null}
    </>
  );
}

function riskFactorLevel(factors: RiskFactor[], metric: RiskMetric): RiskLevel | null {
  return factors.find((factor) => factor.metric === metric)?.level ?? null;
}

function riskLineFor(
  account: AccountValuation,
): { level: RiskLevel; title: string; details: string; action: string } | null {
  const level = account.riskLevel;
  if (level !== "HIGH" && level !== "MEDIUM") return null;
  const details = account.riskFactors.map((factor) => riskFactorText(factor, level)).join(" · ");
  return {
    level,
    title: level === "HIGH" ? "High risk" : "Medium risk",
    details: details || "Risk metric above a threshold",
    action:
      level === "HIGH"
        ? "Add margin or reduce position size."
        : "Watch this account; no action is required yet.",
  };
}

function riskFactorText(factor: RiskFactor, accountLevel: RiskLevel): string {
  // A factor below the account level names that level, so a MEDIUM reason in a
  // HIGH line is not read as a high threshold.
  const levelNote = factor.level === accountLevel ? "" : factor.level;
  const label = levelNote ? ` (${levelNote})` : "";
  if (factor.metric === "ADJUSTED_EQUITY") {
    return `Adjusted equity ${formatUsd(factor.value)} is at or below $0${label}`;
  }
  if (factor.metric === "LIQUIDATION_DISTANCE" || factor.metric === "LOAN_LTV") {
    // The reference and a lower level share one trailing parenthesis.
    const tag = [factor.reference, levelNote].filter(Boolean).join(", ");
    const suffix = tag ? ` (${tag})` : "";
    const comparison = factor.metric === "LIQUIDATION_DISTANCE" ? "at or below" : "at or above";
    return `${riskMetricLabel(factor.metric)} ${formatPercent(factor.value)} ${comparison} ${formatPercent(factor.threshold)}${suffix}`;
  }
  const value =
    factor.metric === "REAL_LEVERAGE" ? formatLeverage(factor.value) : formatRatio(factor.value);
  const threshold =
    factor.metric === "REAL_LEVERAGE"
      ? `${formatDecimal(factor.threshold)}x`
      : formatRatio(factor.threshold);
  const comparison =
    value === threshold ? `at or above ${threshold}` : `${value} at or above ${threshold}`;
  return `${riskMetricLabel(factor.metric)} ${comparison}${label}`;
}

function riskMetricLabel(metric: RiskMetric): string {
  if (metric === "REAL_LEVERAGE") return "Real leverage";
  if (metric === "MAINTENANCE_MARGIN_RATIO") return "MMR";
  if (metric === "LIQUIDATION_DISTANCE") return "Liquidation distance";
  if (metric === "LOAN_LTV") return "Loan LTV";
  return "Adjusted equity";
}

function marginRatioLabel(account: AccountValuation) {
  if (account.platform === "binance") {
    if (account.accountType === "cross_margin") {
      return "Margin level";
    }
    if (account.accountType === "portfolio_margin") {
      return "UniMMR";
    }
  }
  return "Margin ratio";
}

function AccountFeedback({
  account,
  timezone,
  missingReport,
  historical,
}: {
  account: AccountValuation;
  timezone?: string;
  missingReport: boolean;
  historical: boolean;
}) {
  const exceptional =
    account.status === "failed" ||
    account.freshness === "stale" ||
    account.completeness === "incomplete";
  const showConnectionNotice =
    account.accountType !== "manual" &&
    account.connectionStatus &&
    account.connectionStatus !== "enabled";
  return (
    <>
      {exceptional ? (
        <div className={shared.statusGroup}>
          <AccountHealthBadges
            status={account.status}
            freshness={missingReport ? undefined : account.freshness}
            completeness={account.completeness}
            errorClass={account.errorClass}
            errorDetail={account.errorDetail}
          />
          {missingReport ? (
            <span className={shared.muted}>
              No compatible successful account report; holdings and value are unknown.
            </span>
          ) : account.freshness === "stale" ? (
            <span className={shared.muted}>
              Earlier successful account report retained, observed{" "}
              {formatInstant(account.reportObservedAt, timezone)}
              {timezone ? ` · ${timezone}` : ""}.
            </span>
          ) : null}
        </div>
      ) : null}
      {!historical &&
      (!account.selected || account.identityStatus === "archived" || showConnectionNotice) ? (
        <p className={shared.notice}>
          {!account.selected ? "Account is not selected. " : ""}
          {account.identityStatus === "archived" ? "Identity is archived. " : ""}
          {showConnectionNotice ? `Connection is ${account.connectionStatus}.` : ""}
        </p>
      ) : null}
      {account.errorClass ? (
        <p className={shared.alert} role="status">
          <Badge tone="bad">{issueLabel(account.errorClass)}</Badge>
          {account.errorDetail ? ` ${account.errorDetail}` : ""}
        </p>
      ) : null}
      {account.omitted.length > 0 ? (
        <p className={shared.notice}>
          Omitted from the total:{" "}
          {account.omitted.map((item, index) => (
            <span key={item.assetSymbol}>
              {index > 0 ? "; " : ""}
              {item.assetSymbol}
              {item.canonicalAssetSymbol ? ` (mapped to ${item.canonicalAssetSymbol})` : ""}{" "}
              <NumericText>{formatDecimal(item.equity)}</NumericText>{" "}
              <Badge tone="warn">{issueLabel(item.reason)}</Badge>
            </span>
          ))}
        </p>
      ) : null}
    </>
  );
}
