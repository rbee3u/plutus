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
  highLeverage: false,
  omitted: [],
};

function treeWithAccount(
  overrides: Partial<AccountValuation>,
  issues: Overview["issues"] = [],
  leverageThreshold = "3",
) {
  return {
    leverageThreshold,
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
  } satisfies Overview;
}

function markup(tree: Overview) {
  return renderToStaticMarkup(<HoldingsTree portfolioId="portfolio" tree={tree} />);
}

describe("HoldingsTree leverage warning", () => {
  it("badges the platform and identity rows from the account flag", () => {
    const html = markup(treeWithAccount({ realLeverage: "3.24", highLeverage: true }));

    expect(html.match(/>High leverage</g)).toHaveLength(2);
    expect(html).toContain(
      'title="High leverage in main / Portfolio margin (3.24x). Add margin to reduce risk."',
    );
    expect(html).toContain(
      'title="High leverage in Portfolio margin (3.24x). Add margin to reduce risk."',
    );
    expect(html).toContain("aria-describedby=");
  });

  it("names the configured threshold when a rounded ratio equals it", () => {
    const html = markup(treeWithAccount({ realLeverage: "5.0001", highLeverage: true }, [], "5"));

    expect(html).toContain(
      'title="High leverage in Portfolio margin (above 5x). Add margin to reduce risk."',
    );
  });

  it("trusts the server flag even when the ratio would exceed three", () => {
    const html = markup(treeWithAccount({ realLeverage: "3.24", highLeverage: false }));
    expect(html).not.toContain(">High leverage<");
    expect(html).not.toContain("High leverage in");
  });

  it("keeps the tree when there is no warning", () => {
    const html = markup(treeWithAccount({}));
    expect(html).not.toContain(">High leverage<");
    expect(html).not.toContain("High leverage in");
    expect(html).toContain("Binance");
    expect(html).toContain("main");
  });

  it("shows the neutral status when leverage could not be checked", () => {
    const html = markup(
      treeWithAccount({ realLeverage: null, highLeverage: false }, [
        {
          code: "leverage_unavailable",
          detail: "Real leverage could not be checked for every account at this valuation point.",
        },
      ]),
    );
    expect(html).toContain("Leverage warnings could not be checked.");
    expect(html).toContain('role="status"');
    expect(html).not.toContain(">High leverage<");
  });
});
