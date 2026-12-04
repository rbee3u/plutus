import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { AccountValuation, Overview } from "@/api";
import { HoldingsTree } from "./HoldingsTree";

const account: AccountValuation = {
  sourceReportId: "report",
  reportId: "report",
  accountId: "account",
  accountName: "Portfolio margin",
  accountType: "portfolio_margin",
  identityId: "identity",
  identityName: "main",
  platform: "binance",
  selected: true,
  status: "succeeded",
  method: "reported",
  freshness: "fresh",
  completeness: "complete",
  valueUsd: "100",
  reportObservedAt: "2026-10-03T00:00:00Z",
  reportedEquityUsd: "100",
  adjustedEquityUsd: "100",
  availableEquityUsd: "80",
  initialMarginRatio: "0.1",
  maintenanceMarginRatio: "0.01",
  marginRatio: "4.2",
  realLeverage: "1.29",
  riskLevel: null,
  riskFactors: [],
  omitted: [],
};

function treeWithAccount(
  overrides: Partial<AccountValuation>,
  issues: Overview["issues"] = [],
): Overview {
  return {
    context: {
      portfolioId: "portfolio",
      timezone: "UTC",
      cycleId: "cycle",
      evaluatedAt: "2026-10-03T00:00:00Z",
    },
    point: {
      cycleId: "cycle",
      calculationVersion: 1,
      detailState: "full",
      evaluatedAt: "2026-10-03T00:00:00Z",
      totalUsd: "100",
      completeness: "complete",
      accountCount: 1,
      staleAccountCount: 0,
      incompleteAccountCount: 0,
      boundaryContributionUsd: "0",
      boundaryWithdrawalUsd: "0",
    },
    platforms: [
      {
        platform: "binance",
        label: "Binance",
        valueUsd: "100",
        completeness: "complete",
        identities: [
          {
            id: "identity",
            displayName: "main",
            status: "enabled",
            connectionStatus: "enabled",
            valueUsd: "100",
            completeness: "complete",
            accounts: [{ ...account, ...overrides }],
          },
        ],
      },
    ],
    issues,
  };
}

function markup(tree: Overview) {
  return renderToStaticMarkup(<HoldingsTree portfolioId="portfolio" tree={tree} />);
}

describe("HoldingsTree risk levels", () => {
  it("badges the account, identity, and platform rows with HIGH", () => {
    const html = markup(
      treeWithAccount({
        realLeverage: "3.24",
        riskLevel: "HIGH",
        riskFactors: [
          { metric: "REAL_LEVERAGE", value: "3.24", level: "HIGH", threshold: "3" },
          {
            metric: "MAINTENANCE_MARGIN_RATIO",
            value: "0.031",
            level: "MEDIUM",
            threshold: "0.025",
          },
        ],
      }),
    );

    // The identity is collapsed, so the account row appears only after expanding it.
    expect(html.match(/>High risk</g)).toHaveLength(2);
    expect(html).toContain('data-risk-level="HIGH"');
    expect(html).toContain(
      'title="High risk in main / Portfolio margin (high risk: real leverage 3.24x, MMR 0.031). Add margin or reduce position size."',
    );
    expect(html).toContain(
      'title="High risk in Portfolio margin (high risk: real leverage 3.24x, MMR 0.031). Add margin or reduce position size."',
    );
    expect(html).toContain("aria-describedby=");
  });

  it("badges MEDIUM accounts without the critical advice", () => {
    const html = markup(
      treeWithAccount({
        riskLevel: "MEDIUM",
        riskFactors: [
          {
            metric: "MAINTENANCE_MARGIN_RATIO",
            value: "0.026",
            level: "MEDIUM",
            threshold: "0.025",
          },
        ],
      }),
    );

    expect(html.match(/>Medium risk</g)).toHaveLength(2);
    expect(html).toContain('data-risk-level="MEDIUM"');
    expect(html).toContain("Watch these accounts; no action is required yet.");
    expect(html).not.toContain(">High risk<");
  });

  it("names zero equity rather than a negative balance", () => {
    const html = markup(
      treeWithAccount({
        riskLevel: "HIGH",
        riskFactors: [{ metric: "ADJUSTED_EQUITY", value: "0", level: "HIGH", threshold: "0" }],
      }),
    );
    expect(html).toContain("zero equity with an open position");
    expect(html).not.toContain("negative adjusted equity");
  });

  it("trusts the server level even when the ratio is high", () => {
    const html = markup(treeWithAccount({ realLeverage: "3.24" }));
    expect(html).not.toContain(">High risk<");
    expect(html).not.toContain(">Medium risk<");
    expect(html).toContain("Binance");
    expect(html).toContain("main");
  });

  it("shows the neutral status when risk could not be checked", () => {
    const html = markup(
      treeWithAccount({ realLeverage: null }, [
        {
          code: "risk_unavailable",
          detail: "Real leverage could not be checked for every account at this valuation point.",
        },
      ]),
    );
    expect(html).toContain("Risk could not be checked for every account.");
    expect(html).toContain('role="status"');
    expect(html).not.toContain(">High risk<");
  });

  it("names an account that could not be rated", () => {
    const html = markup(
      treeWithAccount({}, [
        {
          code: "risk_unrated",
          detail:
            "Risk could not be rated for 1 account: Kraken / Main (adjusted equity is unavailable).",
        },
      ]),
    );
    expect(html).toContain(
      "Risk could not be rated for 1 account: Kraken / Main (adjusted equity is unavailable).",
    );
  });
});
