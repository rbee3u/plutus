import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { ExposureRow } from "@/api";
import { ExposureBadges, ExposureTable } from "./ExposureTable";

function row(
  overrides: Partial<ExposureRow> & Pick<ExposureRow, "canonicalAssetSymbol">,
): ExposureRow {
  return {
    platformSymbols: [overrides.canonicalAssetSymbol],
    netQuantity: null,
    state: "complete",
    priceUsd: null,
    priceSource: null,
    priceSourceSymbol: null,
    priceSourcePlatform: null,
    valueUsd: null,
    averageCostUsd: null,
    holdingPnlUsd: null,
    platformCount: 0,
    identityCount: 0,
    accountCount: 0,
    unknownAccountCount: 0,
    freshness: "fresh",
    issues: [],
    ...overrides,
  };
}

const rows: ExposureRow[] = [
  row({
    canonicalAssetSymbol: "BTC",
    netQuantity: "0.48213",
    priceUsd: "68420",
    priceSource: "spot",
    priceSourceSymbol: "BTC",
    priceSourcePlatform: "binance",
    valueUsd: "32987.3346",
    averageCostUsd: "61250.5",
    holdingPnlUsd: "345.75",
    platformCount: 2,
    identityCount: 2,
    accountCount: 3,
  }),
  row({
    canonicalAssetSymbol: "DOGE",
    netQuantity: "12000",
    priceUsd: "0.1421",
    priceSource: "spot",
    priceSourceSymbol: "DOGE",
    priceSourcePlatform: "okx",
    valueUsd: "1705.2",
    averageCostUsd: "0.2",
    holdingPnlUsd: "-694.8",
    platformCount: 2,
    identityCount: 2,
    accountCount: 2,
    unknownAccountCount: 1,
    state: "partial",
    issues: [
      {
        code: "exposure_unknown_position",
        detail: "position size unavailable",
        accountId: "account",
        accountName: "Trading",
        symbol: "DOGE",
      },
    ],
  }),
  row({
    canonicalAssetSymbol: "AVAX",
    netQuantity: "0",
    priceUsd: "34.2",
    priceSource: "spot",
    valueUsd: "0",
    platformCount: 1,
    identityCount: 1,
    accountCount: 2,
  }),
  row({
    canonicalAssetSymbol: "LINK",
    platformCount: 1,
    identityCount: 1,
    accountCount: 1,
    unknownAccountCount: 1,
    state: "unknown",
  }),
  row({
    canonicalAssetSymbol: "USDT",
    netQuantity: "1000",
    priceUsd: "1",
    priceSource: "spot",
    valueUsd: "1000",
    platformCount: 1,
    identityCount: 1,
    accountCount: 2,
    freshness: "stale",
  }),
];

function render() {
  return renderToStaticMarkup(
    <ExposureTable
      rows={rows}
      cycleId=""
      openKey={null}
      detailId="detail"
      onToggle={() => {}}
      onSaveAverageCost={async () => {}}
      empty="No exposure"
    />,
  );
}

describe("portfolio exposure table", () => {
  it("renders columns in the shared-header order", () => {
    const html = render();
    const headers = [
      "Asset",
      "Platform",
      "Identity",
      "Account",
      "Net exposure",
      "Price (USD)",
      "Value (USD)",
      "Average cost (USD)",
      "Holding PnL (USD)",
      "Issues",
    ];
    const positions = headers.map((header) => html.indexOf(`>${header}<`));
    expect(positions.every((position) => position >= 0)).toBe(true);
    expect([...positions].sort((a, b) => a - b)).toEqual(positions);
    expect(html).toContain("Portfolio exposure by canonical asset");
  });

  it("renders distinct platform, identity, and account counts", () => {
    const html = render();
    expect(html).toContain('aria-label="2 platforms"');
    expect(html).toContain('aria-label="2 identities"');
    expect(html).toContain('aria-label="3 accounts"');
    expect(html).toContain('aria-label="2 accounts, 1 unknown"');
  });

  it("distinguishes partial, flat, and unknown rows", () => {
    const html = render();
    expect(html).toContain("DOGE");
    expect(html).toContain("Partial");
    expect(html).toContain("Flat");
    expect(html).toContain("Unknown");
    expect(html).toContain("0.48213");
    expect(html).toContain("$32,987.33");
    expect(html).toContain("$1,705.2");
    expect(html).toContain("$0");
  });

  it("keeps a stale row visible in Issues", () => {
    const html = render();
    expect(html).toContain("Stale");
    expect(html).toContain("1,000");
    expect(html).not.toContain("danger");
  });

  it("signs and colors Holding PnL while the gross values stay plain", () => {
    const html = render();
    expect(html).toContain("+$345.75");
    expect(html).toContain("-$694.8");
    expect(html).toContain("pnlPositive");
    expect(html).toContain("pnlNegative");
    expect(html).toContain("$32,987.33");
  });

  it("opens the average cost cell from a labeled trigger", () => {
    const html = render();
    expect(html).toContain('aria-label="Average cost for BTC, 61,250.5 USD. Edit."');
    expect(html).toContain("61,250.5");
    expect(html).toContain('aria-label="Set average cost for AVAX."');
    expect(html).toContain('aria-label="Set average cost for LINK."');
  });

  it("renders only state badges in the compact asset cell", () => {
    expect(renderToStaticMarkup(<ExposureBadges row={rows[0]} />)).not.toContain("Stale");
    expect(renderToStaticMarkup(<ExposureBadges row={rows[1]} />)).toContain("Partial");
    expect(renderToStaticMarkup(<ExposureBadges row={rows[2]} />)).toContain("Flat");
    expect(renderToStaticMarkup(<ExposureBadges row={rows[3]} />)).toContain("Unknown");
    expect(renderToStaticMarkup(<ExposureBadges row={rows[4]} showFreshness />)).toContain("Stale");
  });

  it("labels the reference price trigger for keyboard and pointer users", () => {
    const html = render();
    expect(html).toContain('aria-label="BTC reference price"');
    expect(html).toContain("68,420");
  });
});
