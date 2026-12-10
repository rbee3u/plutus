import { MemoryRouter } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { LoanPositionRow } from "@/api";
import { LoanPositionsTable } from "./LoanPositionsTable";

const item: LoanPositionRow = {
  accountId: "account",
  accountName: "Loans",
  accountType: "loans",
  identityId: "identity",
  identityName: "Owner",
  platform: "binance",
  positionKey: "USDT/BTC",
  loanAssets: [{ assetSymbol: "USDT", amount: "12500" }],
  collateralAssets: [{ assetSymbol: "BTC", amount: "0.50000000" }],
  ltv: "0.5742",
  marginCallLtv: "0.75",
  liquidationLtv: "0.83",
  freshness: "fresh",
  reportObservedAt: "2026-12-08T06:30:00Z",
  issues: [],
};

function render(value: React.ReactNode) {
  return renderToStaticMarkup(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>{value}</MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("Loan presentation", () => {
  it("puts each amount before its asset as separate columns", () => {
    const html = render(<LoanPositionsTable items={[item]} showAccount />);
    const headers = [...html.matchAll(/<th\b[^>]*>(.*?)<\/th>/g)].map((m) =>
      m[1].replace(/<[^>]+>/g, ""),
    );
    expect(headers).toEqual([
      "Platform",
      "Identity",
      "Account",
      "Loan amount",
      "Loan asset",
      "Collateral amount",
      "Collateral asset",
      "LTV",
      "Margin call LTV",
      "Liquidation LTV",
      "Issues",
    ]);
    expect(html.indexOf("12,500")).toBeLessThan(html.indexOf("USDT"));
    expect(html.indexOf("0.5<")).toBeLessThan(html.indexOf("BTC"));
    expect(html).toContain("USDT");
    expect(html).toContain("12,500");
    expect(html).toContain("BTC");
    expect(html).toContain("0.5");
    expect(html).toContain("57.42%");
    expect(html).toContain("75%");
    expect(html).toContain("83%");
    expect(html).not.toContain("0.50000000");
  });

  it("omits ownership columns in account details and renders unknown LTV as —", () => {
    const html = render(
      <LoanPositionsTable
        items={[
          {
            ...item,
            ltv: null,
            marginCallLtv: null,
            liquidationLtv: null,
            issues: [{ code: "loan_ltv_missing", detail: "The platform did not report an LTV." }],
          },
        ]}
      />,
    );
    expect(html).not.toContain(">Platform</th>");
    expect(html).not.toContain(">Identity</th>");
    expect(html).not.toContain(">Account</th>");
    expect(html).toContain("—");
    expect(html).not.toContain(">0%<");
    expect(html).toContain("1 issue");
  });

  it.each([true, false])(
    "keeps every loan header single-line and aligns numbers right, text left (%s)",
    (showAccount) => {
      const html = render(<LoanPositionsTable items={[item]} showAccount={showAccount} />);
      const headerCells = [...html.matchAll(/<th\b[^>]*>(.*?)<\/th>/g)];
      const headerTags = [...html.matchAll(/<th\b[^>]*>/g)].map((match) => match[0]);
      const cellTags = [...html.matchAll(/<td\b[^>]*>/g)].map((match) => match[0]);
      const headers = headerCells.map((match) => match[1].replace(/<[^>]+>/g, ""));
      expect(headerCells[headers.indexOf("Loan amount")][1]).toBe("Loan amount");
      expect(headerCells[headers.indexOf("Collateral amount")][1]).toBe("Collateral amount");
      expect(headerTags).toHaveLength(showAccount ? 11 : 8);
      expect(cellTags).toHaveLength(showAccount ? 11 : 8);
      const numericColumns = showAccount
        ? [false, false, false, true, false, true, false, true, true, true, false]
        : [true, false, true, false, true, true, true, false];
      const numericTag = (tag: string) => /numeric/.test(tag);
      expect(headerTags.map(numericTag)).toEqual(numericColumns);
      expect(cellTags.map(numericTag)).toEqual(numericColumns);
      expect([...headerTags, ...cellTags].some((tag) => /alignStart|alignEnd/.test(tag))).toBe(
        false,
      );
      const pad = showAccount ? "padding-inline-start:40px" : "padding-inline-start:50px";
      expect(html.split(pad)).toHaveLength(7);
    },
  );

  it("sizes both layouts from content in pixels", () => {
    const columns = (html: string) =>
      [...html.matchAll(/<col style="width:([^"]+)"/g)].map((match) => match[1]);
    expect(columns(render(<LoanPositionsTable items={[item]} showAccount />))).toEqual([
      "97px",
      "85px",
      "82px",
      "99px",
      "138px",
      "127px",
      "142px",
      "48px",
      "114px",
      "114px",
    ]);
    expect(columns(render(<LoanPositionsTable items={[item]} />))).toEqual([
      "100px",
      "136px",
      "130px",
      "152px",
      "104px",
      "140px",
      "138px",
    ]);
  });

  it("keeps a multi-asset position on one row with aligned asset and amount lines", () => {
    const html = render(
      <LoanPositionsTable
        items={[
          {
            ...item,
            loanAssets: [
              { assetSymbol: "USDT", amount: "8000" },
              { assetSymbol: "USDC", amount: "2000" },
            ],
            collateralAssets: [
              { assetSymbol: "BTC", amount: "0.3" },
              { assetSymbol: "ETH", amount: "1.84" },
            ],
          },
        ]}
      />,
    );
    expect(html.match(/<tr>/g)).toHaveLength(2);
    expect(html).toContain("USDC");
    expect(html).toContain("2,000");
    expect(html).toContain("ETH");
    expect(html).toContain("1.84");
  });
});
