import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { ExposureCoverage, ExposureSummary, ReadContext } from "@/api";
import { ExposureSummaryBar } from "./ExposureSummaryBar";

const context: ReadContext = {
  portfolioId: "portfolio",
  timezone: "Asia/Shanghai",
  cycleId: "cycle",
  evaluatedAt: "2026-11-24T05:01:00Z",
};

const coverage: ExposureCoverage = {
  complete: true,
  missingAccountIds: [],
  missingAccountCount: 0,
  staleAccountCount: 0,
  excludedAssetCount: 0,
  unattributedPositionCount: 0,
};

function summary(overrides: Partial<ExposureSummary> = {}): ExposureSummary {
  return {
    assetCount: 16,
    longCount: 15,
    shortCount: 1,
    flatCount: 0,
    partialCount: 0,
    unknownCount: 0,
    stablecoinValueUsd: "82260.40855",
    nonStablecoinValueUsd: "86020.10881061669",
    totalValueUsd: "168280.51736061668",
    totalHoldingPnlUsd: "0",
    unpricedAssetCount: 0,
    unpricedAssetSymbols: [],
    stablecoinSymbols: ["USD", "USDC", "USDT"],
    completeness: "complete",
    freshness: "fresh",
    ...overrides,
  };
}

function render(value: ExposureSummary, scope: ExposureCoverage = coverage, filtered = false) {
  return renderToStaticMarkup(
    <ExposureSummaryBar context={context} summary={value} coverage={scope} filtered={filtered} />,
  );
}

describe("ExposureSummaryBar", () => {
  it("shows the gross USD amounts and the holding PnL estimate with secondary counts", () => {
    const html = render(summary());
    expect(html).toContain("PORTFOLIO GROSS EXPOSURE");
    expect(html).toContain("16 assets · 15 long · 1 short");
    expect(html).toContain("Stablecoins");
    expect(html).toContain("$82,260.41");
    expect(html).toContain("Non-stablecoins");
    expect(html).toContain("$86,020.11");
    expect(html).toContain("Total");
    expect(html).toContain("$168,280.52");
    expect(html).toContain("Holding PnL");
    expect(html).not.toContain("Gross USD value is partial");
    expect(html).not.toContain("Incomplete");
    expect(html).not.toContain("How it works");
  });

  it("marks a class with no known value as unknown and names the value omissions", () => {
    const html = render(
      summary({
        stablecoinValueUsd: null,
        totalValueUsd: "86020.10881061669",
        unpricedAssetCount: 2,
        unpricedAssetSymbols: ["USD", "USDT"],
        partialCount: 1,
        completeness: "incomplete",
      }),
      {
        ...coverage,
        complete: false,
        missingAccountCount: 1,
        missingAccountIds: ["account"],
        unattributedPositionCount: 1,
      },
    );
    expect(html).toContain("—");
    expect(html).toContain("Unknown");
    expect(html).toContain("Incomplete");
    expect(html).toContain("1 partial");
    expect(html).toContain("Gross USD value is partial");
    expect(html).toContain("2 assets without a USD value (USD, USDT)");
    expect(html).toContain("1 partial row");
    expect(html).toContain("1 account missing");
    expect(html).toContain("1 position unattributed");
    expect(html).toContain(
      'aria-label="Gross USD value details: Unpriced rows, partial rows, missing accounts, and unattributed positions leave totals incomplete; known inputs are still summed."',
    );
  });

  it("names only the active cause in the value-note disclosure", () => {
    const html = render(summary({ partialCount: 1 }));
    expect(html).toContain("1 partial row");
    expect(html).toContain(
      'aria-label="Gross USD value details: Partial rows leave totals incomplete; known inputs are still summed."',
    );
    expect(html).not.toContain("Unpriced rows");
  });

  it("keeps known zero distinct from unknown without adding a sign", () => {
    const html = render(
      summary({
        stablecoinValueUsd: "200",
        nonStablecoinValueUsd: "0",
        totalValueUsd: "200",
      }),
    );
    expect(html).toContain("$200");
    expect(html).toContain("$0");
    expect(html).not.toContain("-$");
    expect(html).not.toContain("Unknown");
  });

  it("shows the signed estimate", () => {
    const html = render(summary({ totalHoldingPnlUsd: "1897.45" }));
    expect(html).toContain("+$1,897.45");
    expect(html).toContain("pnlPositive");
  });

  it("colors a loss and keeps a known zero unsigned", () => {
    expect(render(summary({ totalHoldingPnlUsd: "-42.25" }))).toContain("-$42.25");
    expect(render(summary({ totalHoldingPnlUsd: "-42.25" }))).toContain("pnlNegative");
    const zero = render(summary({ totalHoldingPnlUsd: "0" }));
    expect(zero).toContain("$0");
    expect(zero).not.toContain("+$0");
  });

  it("marks an all-unknown estimate as unknown, not zero", () => {
    const html = render(summary({ totalHoldingPnlUsd: null }));
    expect(html).toContain("Unknown");
    expect(html).not.toContain("+$0");
  });

  it("labels a filtered summary", () => {
    expect(render(summary(), coverage, true)).toContain("FILTERED GROSS EXPOSURE");
    expect(render(summary(), coverage, true)).not.toContain("PORTFOLIO GROSS EXPOSURE");
  });
});
