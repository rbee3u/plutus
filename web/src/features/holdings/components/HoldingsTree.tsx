import { ChevronRight, CircleAlert, Plus, TriangleAlert } from "lucide-react";
import { useId, useState, type ReactNode } from "react";
import type { AccountValuation, Overview as Tree, RiskFactor, RiskLevel } from "@/api";
import { type ManualTarget } from "../dialogs/manual";
import { ManualDialog } from "../dialogs/ManualBalances";
import { IconButton } from "@/shared/ui/IconButton";
import { AccountDetail } from "@/features/holdings/components/AccountDetail";
import {
  formatAmount,
  formatLeverage,
  formatPercent,
  formatRatio,
  parseDecimal,
} from "@/shared/lib/amount";
import { iconSize } from "@/shared/icons/iconSizes";
import { Badge } from "@/shared/ui/Badge";
import { NumericText } from "@/shared/ui/NumericText";
import styles from "@/features/holdings/styles.module.css";
import shared from "@/shared/styles/page.module.css";

export function HoldingsTree({ portfolioId, tree }: { portfolioId: string; tree: Tree }) {
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set());
  const [manualTarget, setManualTarget] = useState<ManualTarget | null>(null);
  const titleId = useId();
  const totalUsdDecimal = parseDecimal(tree.point?.totalUsd);
  const riskUnavailable = tree.issues.some(
    (issue) => issue.code === "risk_unavailable" || issue.code === "risk_policy_unavailable",
  );
  const unrated = tree.issues.find((issue) => issue.code === "risk_unrated");

  function toggle(key: string) {
    setExpanded((current) => {
      const next = new Set(current);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  }

  return (
    <section className={styles.treeCard} aria-labelledby={titleId}>
      <div className={styles.treeCardHeader}>
        <h2 id={titleId} className={styles.treeCardTitle}>
          Holdings tree
        </h2>
      </div>
      {riskUnavailable ? (
        <p className={styles.leverageRiskNotice} role="status">
          <CircleAlert size={iconSize.sm} aria-hidden="true" />
          Risk could not be checked for every account.
        </p>
      ) : null}
      {unrated ? (
        <p className={styles.leverageRiskNotice} role="status">
          <CircleAlert size={iconSize.sm} aria-hidden="true" />
          {unrated.detail}
        </p>
      ) : null}
      {tree.platforms.length === 0 ? (
        <p className={shared.muted}>No accounts to display.</p>
      ) : (
        <ul
          className={styles.holdingsTree}
          aria-label="Holdings tree at the latest valuation point"
        >
          {tree.platforms.map((platform) => {
            const platformUsdDecimal = parseDecimal(platform.valueUsd);
            const percent =
              totalUsdDecimal && platformUsdDecimal && !totalUsdDecimal.isZero()
                ? platformUsdDecimal.dividedBy(totalUsdDecimal).toFixed()
                : null;
            const platformRisk = riskEntriesForPlatform(platform);
            return (
              <TreeNode
                key={platform.platform}
                name={platform.label}
                value={platform.valueUsd}
                percent={percent}
                riskLevel={riskLevelOf(platformRisk)}
                riskDescription={riskDescriptionFor(platformRisk)}
                level="platform"
                open={!expanded.has(`platform:${platform.platform}`)}
                onToggle={() => toggle(`platform:${platform.platform}`)}
              >
                <ul className={styles.treeChildren}>
                  {platform.identities.map((identity) => {
                    const identityUsdDecimal = parseDecimal(identity.valueUsd);
                    const identityPercent =
                      totalUsdDecimal && identityUsdDecimal && !totalUsdDecimal.isZero()
                        ? identityUsdDecimal.dividedBy(totalUsdDecimal).toFixed()
                        : null;
                    const identityRisk = riskEntriesForAccounts(identity.accounts);
                    return (
                      <TreeNode
                        key={identity.id}
                        name={identity.displayName}
                        value={identity.valueUsd}
                        percent={identityPercent}
                        riskLevel={riskLevelOf(identityRisk)}
                        riskDescription={riskDescriptionFor(identityRisk)}
                        actions={
                          <IconButton
                            label={`Add manual balance for ${identity.displayName}`}
                            onClick={() => setManualTarget({ identityId: identity.id })}
                          >
                            <Plus size={iconSize.sm} aria-hidden="true" />
                          </IconButton>
                        }
                        level="identity"
                        open={expanded.has(`identity:${identity.id}`)}
                        onToggle={() => toggle(`identity:${identity.id}`)}
                      >
                        <ul className={styles.treeChildren}>
                          {identity.accounts.map((account) => {
                            const accountRisk = riskEntriesForAccounts([account]);
                            return (
                              <TreeNode
                                key={account.accountId}
                                name={account.accountName}
                                actionName={`balances and positions for ${account.accountName}`}
                                value={account.valueUsd}
                                riskLevel={riskLevelOf(accountRisk)}
                                riskDescription={riskDescriptionFor(accountRisk)}
                                level="account"
                                open={expanded.has(`account:${account.accountId}`)}
                                onToggle={() => toggle(`account:${account.accountId}`)}
                              >
                                <div
                                  className={`${styles.treeChildren} ${styles.treeAccountDetail}`}
                                >
                                  <AccountDetail
                                    portfolioId={portfolioId}
                                    account={account}
                                    onManual={setManualTarget}
                                    cycleId={tree.context.cycleId ?? ""}
                                    timezone={tree.context.timezone}
                                  />
                                </div>
                              </TreeNode>
                            );
                          })}
                        </ul>
                      </TreeNode>
                    );
                  })}
                </ul>
              </TreeNode>
            );
          })}
        </ul>
      )}
      <ManualDialog
        portfolioId={portfolioId}
        target={manualTarget}
        onClose={() => setManualTarget(null)}
      />
    </section>
  );
}

type RiskEntry = {
  identityName?: string;
  accountName: string;
  level: RiskLevel;
  reasons: string;
};

function riskEntriesForAccounts(accounts: ReadonlyArray<AccountValuation>): RiskEntry[] {
  return accounts.flatMap((account) => {
    if (account.riskLevel !== "HIGH" && account.riskLevel !== "MEDIUM") {
      return [];
    }
    const reasons = account.riskFactors.map(riskFactorReason).join(", ");
    return [
      {
        accountName: account.accountName,
        level: account.riskLevel,
        reasons,
      },
    ];
  });
}

function riskFactorReason(factor: RiskFactor): string {
  if (factor.metric === "REAL_LEVERAGE") return `real leverage ${formatLeverage(factor.value)}`;
  if (factor.metric === "MAINTENANCE_MARGIN_RATIO") return `MMR ${formatRatio(factor.value)}`;
  if (factor.metric === "LIQUIDATION_DISTANCE") {
    const reference = factor.reference ? ` (${factor.reference})` : "";
    return `liquidation distance ${formatPercent(factor.value)}${reference}`;
  }
  if (factor.metric === "LOAN_LTV") {
    const reference = factor.reference ? ` (${factor.reference})` : "";
    return `loan LTV ${formatPercent(factor.value)}${reference}`;
  }
  const adjusted = parseDecimal(factor.value);
  return adjusted !== null && adjusted.lt(0)
    ? "negative adjusted equity"
    : "zero equity with an open position";
}

function riskEntriesForPlatform(platform: Tree["platforms"][number]): RiskEntry[] {
  return platform.identities.flatMap((identity) =>
    riskEntriesForAccounts(identity.accounts).map((entry) => ({
      ...entry,
      identityName: identity.displayName,
    })),
  );
}

function riskLevelOf(entries: RiskEntry[]): RiskLevel | undefined {
  if (entries.some((entry) => entry.level === "HIGH")) return "HIGH";
  if (entries.some((entry) => entry.level === "MEDIUM")) return "MEDIUM";
  return undefined;
}

/**
 * Ancestors aggregate levels, never a parent ratio. Each account keeps its own
 * level and the metrics that reached a threshold.
 */
function riskDescriptionFor(entries: RiskEntry[]): string | undefined {
  if (entries.length === 0) return undefined;
  const worst = riskLevelOf(entries);
  const labels = entries.map((entry) => {
    const account = entry.identityName
      ? `${entry.identityName} / ${entry.accountName}`
      : entry.accountName;
    const level = entry.level === "HIGH" ? "high" : "medium";
    return entry.reasons
      ? `${account} (${level} risk: ${entry.reasons})`
      : `${account} (${level} risk)`;
  });
  const title = worst === "HIGH" ? "High risk" : "Medium risk";
  const action =
    worst === "HIGH"
      ? "Add margin or reduce position size."
      : "Watch these accounts; no action is required yet.";
  return `${title} in ${labels.join(", ")}. ${action}`;
}

/** Native disclosure buttons keep each level operable without ARIA tree navigation. */
function TreeNode({
  name,
  actionName = name,
  value,
  percent,
  riskLevel,
  riskDescription,
  level,
  open,
  onToggle,
  children,
  actions,
}: {
  name: string;
  actionName?: string;
  value: string | null | undefined;
  percent?: string | null;
  riskLevel?: RiskLevel;
  riskDescription?: string;
  level: "platform" | "identity" | "account";
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
  actions?: ReactNode;
}) {
  const contentId = useId();
  const amount = formatAmount(value);
  const showPercent =
    (level === "platform" || level === "identity") && parseDecimal(percent)?.gt(0);
  const describedBy = riskDescription
    ? `${contentId}-value ${contentId}-risk`
    : `${contentId}-value`;

  return (
    <li className={styles.treeNode}>
      <div className={styles.treeNodeRow}>
        <button
          type="button"
          className={`${styles.treeNodeButton} ${level === "platform" ? styles.treePlatform : level === "identity" ? styles.treeIdentity : ""}`}
          aria-label={`${open ? "Collapse" : "Expand"} ${actionName}`}
          aria-describedby={describedBy}
          aria-expanded={open}
          aria-controls={open ? contentId : undefined}
          onClick={onToggle}
        >
          <ChevronRight
            size={iconSize.sm}
            aria-hidden="true"
            className={open ? shared.chevronOpen : shared.chevron}
          />
          <span className={styles.treeNodeText}>
            <span className={styles.treeNodeLeft}>
              <span className={styles.treeNodeName}>{name}</span>
              {riskLevel ? (
                <Badge tone={riskLevel === "HIGH" ? "bad" : "warn"} title={riskDescription}>
                  <span className={styles.leverageRiskBadge} data-risk-level={riskLevel}>
                    <TriangleAlert size={iconSize.xs} aria-hidden="true" />
                    {riskLevel === "HIGH" ? "High risk" : "Medium risk"}
                  </span>
                </Badge>
              ) : null}
            </span>
            <span className={styles.treeNodeRight}>
              <span className={styles.treeNodeValue} id={`${contentId}-value`}>
                <NumericText>{amount === "—" ? amount : `$${amount}`}</NumericText>
              </span>
              {showPercent ? (
                <span className={styles.treeNodeBadge}>
                  <NumericText>{formatPercent(percent)}</NumericText>
                </span>
              ) : null}
            </span>
          </span>
          {riskDescription ? (
            <span id={`${contentId}-risk`} className={shared.srOnly}>
              {riskDescription}
            </span>
          ) : null}
        </button>
        {actions}
      </div>
      {open ? <div id={contentId}>{children}</div> : null}
    </li>
  );
}
