import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { BalanceRow } from "@/api";
import { DataTable } from "@/shared/ui/DataTable";
import { BALANCE_COLUMNS, balanceRow, cashBalance, riskExposureUsd } from "./BalancesTable";

const balance: BalanceRow = {
  interest: null,
  accountId: "account",
  accountName: "Funding",
  accountType: "funding",
  identityId: "identity",
  identityName: "Owner",
  platform: "okx",
  assetId: "asset",
  assetSymbol: "XBT",
  canonicalAssetSymbol: "BTC",
  equity: "0.123456789",
  availableToWithdraw: "0.12",
  availableToTrade: "0.1",
  liability: "0",
  unrealizedPnl: null,
  priceUsd: "50000",
  equityUsd: "6172.83945",
  noPrice: false,
  freshness: "fresh",
  reportObservedAt: "2026-10-03T00:00:00Z",
};

function render(item: BalanceRow) {
  return renderToStaticMarkup(
    <DataTable
      caption="Balances"
      columns={BALANCE_COLUMNS}
      rows={[balanceRow(item, "Asia/Shanghai")]}
    />,
  );
}

describe("shared balance cells", () => {
  it("prioritizes USD valuation and displays quiet Issues column when healthy", () => {
    expect(BALANCE_COLUMNS.map(({ key, header }) => [key, header])).toEqual([
      ["symbol", "Asset"],
      ["equity", "Equity"],
      ["cashBalance", "Cash"],
      ["priceUsd", "Price (USD)"],
      ["equityUsd", "Equity (USD)"],
      ["liability", "Liability"],
      ["unrealizedPnl", "Unrealized PnL"],
      ["riskExposure", "Risk exposure"],
      ["issues", "Issues"],
    ]);
    const row = balanceRow(balance, "Asia/Shanghai");
    expect(row.equity).toBe("0.123457");
    expect(row.priceUsd).toBe("50,000");
    expect(row.equityUsd).toBe("6,172.84");
    expect(row.liability).toBe("0");
    expect(row.unrealizedPnl).toBe("—");
    expect(row.riskExposure).toBe("—");
    const symbol = renderToStaticMarkup(<>{row.symbol}</>);
    expect(symbol).toContain("XBT");
    expect(symbol.indexOf("XBT")).toBeLessThan(symbol.indexOf("Canonical asset: BTC"));
    expect(symbol).toContain("Canonical asset: BTC");
    const issues = renderToStaticMarkup(<>{row.issues}</>);
    expect(issues.replace(/<[^>]*>/g, "")).toBe("—");
    expect(issues).not.toContain("Stale");
    expect(issues).not.toContain(">fresh</span>");
    // Keep one composition check; the named cells above own their financial values.
    expect(render(balance)).toContain("6,172.84");
  });

  it("exposes a stale disclosure in Issues for carried-forward reports", () => {
    const row = balanceRow({ ...balance, freshness: "stale" }, "Asia/Shanghai");
    const html = renderToStaticMarkup(<>{row.issues}</>);
    expect(html).toContain('aria-label="Stale report for XBT"');
    expect(html).toContain("Stale</span>");
  });

  it("leaves Cash and Risk exposure headers as plain labels", () => {
    const html = render(balance);
    expect(html).toContain(">Cash</th>");
    expect(html).toContain(">Risk exposure</th>");
    expect(html).not.toContain("Cash definition");
    expect(html).not.toContain("Risk exposure definition");
  });

  it("discloses unpaid interest inside the liability and never adds a column", () => {
    const row = balanceRow({ ...balance, liability: "10.5", interest: "0.5" }, "Asia/Shanghai");
    const html = renderToStaticMarkup(<>{row.liability}</>);
    expect(html).toContain('aria-label="XBT liability 10.5"');
    expect(html).toContain("10.5");
    const withoutInterest = balanceRow(
      { ...balance, liability: "10.5", interest: "0" },
      "Asia/Shanghai",
    );
    expect(withoutInterest.liability).toBe("10.5");
  });

  it("keeps healthy issue column quiet and unpriced equity explicit", () => {
    const row = balanceRow(
      {
        ...balance,
        reportObservedAt: null,
        noPrice: true,
        priceUsd: null,
        equityUsd: null,
      },
      "Asia/Shanghai",
    );
    expect(row.equity).toBe("0.123457");
    expect(row.equityUsd).toBe("—");
    expect(renderToStaticMarkup(<>{row.priceUsd}</>)).toContain("Missing price");
    const issues = renderToStaticMarkup(<>{row.issues}</>);
    expect(issues.replace(/<[^>]*>/g, "")).toBe("—");
  });

  it("shows the coin amount held before unrealized PnL", () => {
    expect(cashBalance({ ...balance, unrealizedPnl: "0.023456789" }, "0.123456789")).toEqual({
      kind: "value",
      text: "0.1",
    });
    expect(cashBalance({ ...balance, unrealizedPnl: "0.5" }, "0.5")).toEqual({
      kind: "value",
      text: "0",
    });
    expect(cashBalance({ ...balance, unrealizedPnl: "3" }, "1")).toEqual({
      kind: "value",
      text: "-2",
    });
  });

  it("names why a cash balance is unavailable instead of substituting zero", () => {
    expect(cashBalance({ ...balance, unrealizedPnl: null }, "0.5")).toEqual({
      kind: "unavailable",
      reason: "no_unrealized_pnl",
    });
    expect(cashBalance({ ...balance, unrealizedPnl: "1" }, null)).toEqual({
      kind: "unavailable",
      reason: "unknown_equity",
    });
    expect(cashBalance({ ...balance, unrealizedPnl: "not a decimal" }, "1")).toEqual({
      kind: "unavailable",
      reason: "invalid_input",
    });
    const row = balanceRow({ ...balance, unrealizedPnl: null }, "Asia/Shanghai");
    const html = renderToStaticMarkup(<>{row.cashBalance}</>);
    expect(html).toContain('aria-label="XBT cash balance unavailable"');
    expect(html.replace(/<[^>]*>/g, "")).toBe("—");
  });

  it("renders the signed exposure without profit color and explains an unavailable value", () => {
    const known = balanceRow(
      { ...balance, riskExposure: "-1.20309", priceSource: "spot" },
      "Asia/Shanghai",
    );
    const knownHtml = renderToStaticMarkup(<>{known.riskExposure}</>);
    expect(knownHtml).toContain('aria-label="XBT risk exposure -1.20309"');
    expect(knownHtml).toContain("-1.20309");
    expect(knownHtml).not.toContain("pnlNegative");

    const unavailable = balanceRow(
      {
        ...balance,
        riskExposure: null,
        riskExposureUnavailableReason: "not_unified",
      },
      "Asia/Shanghai",
    );
    const html = renderToStaticMarkup(<>{unavailable.riskExposure}</>);
    expect(html).toContain('aria-label="XBT risk exposure unavailable"');
    expect(html.replace(/<[^>]*>/g, "")).toBe("—");
  });

  it("discloses a contract-only row on the asset symbol and uses the contract mark price", () => {
    const item: BalanceRow = {
      ...balance,
      equity: "0",
      liability: "0",
      equityUsd: "0",
      riskExposure: "0.5",
      contractOnly: true,
      noPrice: true,
      priceUsd: "50000",
      priceSource: "contract",
      priceSourceSymbol: "XBTUSDT",
    };
    const row = balanceRow(item, "Asia/Shanghai");
    const symbol = renderToStaticMarkup(<>{row.symbol}</>);
    expect(symbol).toContain('aria-label="XBT"');
    // The disclosure lives in the closed popover, so the row no longer shows the text.
    expect(symbol).not.toContain("Contract only");
    const price = renderToStaticMarkup(<>{row.priceUsd}</>);
    expect(price).toContain('aria-label="XBT contract mark price source"');
    expect(price).toContain("50,000");
    expect(price).not.toContain("Missing price");
  });

  it("leaves a symbol without contract-only exposure as plain text", () => {
    const row = balanceRow({ ...balance, canonicalAssetSymbol: "XBT" }, "Asia/Shanghai");
    expect(renderToStaticMarkup(<>{row.symbol}</>)).not.toContain("<button");
  });
});

describe("risk exposure USD disclosure", () => {
  const item = (values: Partial<BalanceRow>): BalanceRow => ({
    ...balance,
    assetSymbol: "ADA",
    canonicalAssetSymbol: "ADA",
    priceSource: "spot",
    ...values,
  });

  it("derives the signed USD value with the shared USD format", () => {
    expect(riskExposureUsd(item({ riskExposure: "107.088", priceUsd: "0.1458" }))).toEqual({
      kind: "usd",
      text: "$15.61",
    });
    expect(riskExposureUsd(item({ riskExposure: "-5.198", priceUsd: "1721.57" }))).toEqual({
      kind: "usd",
      text: "-$8,948.72",
    });
    expect(riskExposureUsd(item({ riskExposure: "9.43609", priceUsd: "40.61" }))).toEqual({
      kind: "usd",
      text: "$383.2",
    });
  });

  it("keeps a known zero at $0 even without a price", () => {
    expect(riskExposureUsd(item({ riskExposure: "0", priceUsd: "4.753" }))).toEqual({
      kind: "usd",
      text: "$0",
    });
    expect(riskExposureUsd(item({ riskExposure: "0", priceUsd: null }))).toEqual({
      kind: "usd",
      text: "$0",
    });
    expect(
      riskExposureUsd(item({ riskExposure: "0", priceUsd: "50000", priceSource: "contract" })),
    ).toEqual({ kind: "usd", text: "$0" });
  });

  it("names a missing or nonpositive price instead of inventing a value", () => {
    for (const priceUsd of [null, "0", "-1", "not-a-number"]) {
      expect(riskExposureUsd(item({ riskExposure: "-0.5", priceUsd }))).toEqual({
        kind: "unavailable",
        text: "USD value unavailable: price is missing.",
      });
    }
  });

  it("identifies the contract mark price fallback", () => {
    expect(
      riskExposureUsd(item({ riskExposure: "-0.5", priceUsd: "50000", priceSource: "contract" })),
    ).toEqual({
      kind: "usd",
      text: "-$25,000",
      note: "at contract mark price",
    });
  });

  it("does not disclose a USD value for an unavailable exposure", () => {
    expect(
      riskExposureUsd(item({ riskExposure: null, riskExposureUnavailableReason: "not_unified" })),
    ).toBeNull();
  });

  it("renders a disclosure trigger only for a parsable exposure", () => {
    const known = balanceRow(
      item({ riskExposure: "107.088", priceUsd: "0.1458" }),
      "Asia/Shanghai",
    );
    const html = renderToStaticMarkup(<>{known.riskExposure}</>);
    expect(html).toContain('aria-label="ADA risk exposure 107.088"');
    expect(html).toContain("107.088");
    expect(html).toContain("<button");

    const invalid = balanceRow(item({ riskExposure: "not-a-number" }), "Asia/Shanghai");
    expect(renderToStaticMarkup(<>{invalid.riskExposure}</>)).toBe("—");
  });
});
