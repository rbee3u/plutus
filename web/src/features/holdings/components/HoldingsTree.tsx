import { ChevronRight, CircleAlert, Plus, TriangleAlert } from "lucide-react";
import { useId, useState, type ReactNode } from "react";
import type { AccountValuation, Overview as Tree } from "@/api";
import { type ManualTarget } from "../dialogs/manual";
import { ManualDialog } from "../dialogs/ManualBalances";
import { IconButton } from "@/shared/ui/IconButton";
import { AccountDetail } from "@/features/holdings/components/AccountDetail";
import { formatAmount, formatLeverage, formatPercent, parseDecimal } from "@/shared/lib/amount";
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
  const leverageUnavailable = tree.issues.some((issue) => issue.code === "leverage_unavailable");
  const thresholdDisplay = tree.leverageThreshold ? formatLeverage(tree.leverageThreshold) : null;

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
      {leverageUnavailable ? (
        <p className={styles.leverageRiskNotice} role="status">
          <CircleAlert size={iconSize.sm} aria-hidden="true" />
          Leverage warnings could not be checked.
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
                riskDescription={riskDescriptionFor("platform", platformRisk, thresholdDisplay)}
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
                        riskDescription={riskDescriptionFor(
                          "identity",
                          identityRisk,
                          thresholdDisplay,
                        )}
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
                            const accountRiskDescription = account.highLeverage
                              ? highLeverageAccountDescription(account, thresholdDisplay)
                              : undefined;
                            return (
                              <TreeNode
                                key={account.accountId}
                                name={account.accountName}
                                actionName={`balances and positions for ${account.accountName}`}
                                value={account.valueUsd}
                                riskDescription={accountRiskDescription}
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
                                    highlightLeverageRisk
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

type LeverageWarningEntry = {
  identityName?: string;
  accountName: string;
  display: string;
};

function riskEntriesForAccounts(accounts: ReadonlyArray<AccountValuation>): LeverageWarningEntry[] {
  return accounts.flatMap((account) => {
    if (!account.highLeverage || account.realLeverage == null) {
      return [];
    }
    return [{ accountName: account.accountName, display: formatLeverage(account.realLeverage) }];
  });
}

function riskEntriesForPlatform(platform: Tree["platforms"][number]): LeverageWarningEntry[] {
  return platform.identities.flatMap((identity) =>
    riskEntriesForAccounts(identity.accounts).map((entry) => ({
      ...entry,
      identityName: identity.displayName,
    })),
  );
}

/** The account names its own known ratio; ancestors only aggregate the flags. */
function highLeverageAccountDescription(
  account: AccountValuation,
  thresholdDisplay: string | null,
): string {
  const display = account.realLeverage == null ? null : formatLeverage(account.realLeverage);
  const limit = thresholdDisplay
    ? `above ${thresholdDisplay}`
    : "above your high-leverage threshold";
  const ambiguous = display !== null && display === thresholdDisplay;
  return display === null || ambiguous
    ? `Real leverage is ${limit}. Add margin to reduce risk.`
    : `Real leverage ${display} is ${limit}. Add margin to reduce risk.`;
}

/**
 * Ancestors aggregate flags, never a parent ratio. A ratio whose two-decimal
 * display equals the threshold would read as "not above", so it names the
 * threshold value instead.
 */
function riskDescriptionFor(
  level: "identity" | "platform",
  entries: LeverageWarningEntry[],
  thresholdDisplay: string | null,
): string | undefined {
  if (entries.length === 0) return undefined;
  const labels = entries.map((entry) => {
    const account =
      level === "platform" && entry.identityName
        ? `${entry.identityName} / ${entry.accountName}`
        : entry.accountName;
    const shown =
      thresholdDisplay !== null && entry.display === thresholdDisplay
        ? `above ${thresholdDisplay}`
        : entry.display;
    return `${account} (${shown})`;
  });
  return `High leverage in ${labels.join(", ")}. Add margin to reduce risk.`;
}

/** Native disclosure buttons keep each level operable without ARIA tree navigation. */
function TreeNode({
  name,
  actionName = name,
  value,
  percent,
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
              {riskDescription ? (
                <Badge tone="bad" title={riskDescription}>
                  <span className={styles.leverageRiskBadge} data-leverage-warning="true">
                    <TriangleAlert size={iconSize.xs} aria-hidden="true" />
                    High leverage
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
