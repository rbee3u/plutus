import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { PositionRow } from "@/api";
import { DataTable } from "@/shared/ui/DataTable";
import {
  POSITION_COLUMNS,
  contractDetailRows,
  entryNotionalUsd,
  liquidationDistance,
  liquidationPriceDescription,
  liquidationPriceUnavailableReason,
  liquidationPriceValue,
  positionMarginDescription,
  positionRow,
} from "./PositionsTable";

const position: PositionRow = {
  displayLeverage: "3",
  singleCoinLeverageState: null,
  singleCoinLeverage: null,
  singleCoinLeverageReason: null,
  marginUnavailableCode: null,
  contractSize: null,
  entryPrice: null,
  liquidationPrice: null,
  accountId: "account",
  accountName: "Trading",
  accountType: "trading",
  accountStructure: "okx_unified",
  accountMarginMode: "okx_mcm",
  identityId: "identity",
  identityName: "Owner",
  platform: "okx",
  positionKey: "BTC-USD-SWAP:net",
  futuresContractId: "futuresContract",
  futuresSymbol: "BTC-USD-SWAP",
  kind: "inverse_perpetual",
  side: "short",
  positionMode: "one_way",
  sourceQuantity: "2",
  sourceQuantityUnit: "contracts",
  size: "-200",
  sizeSymbol: "USD",
  baseAssetSymbol: "BTC",
  quoteAssetSymbol: "USD",
  settlementAssetSymbol: "BTC",
  markPrice: "50000",
  unrealizedPnl: "0.000123456789",
  marginSetting: "cross",
  portfolioMargin: false,
  settlementMargin: "0.002",
  reportedMargin: "100",
  marginAssetSymbol: "USD",
  marginBasis: "initial",
  marginSource: "reported",
  reportedLeverage: "3",
  notionalUsd: "200",
  freshness: "fresh",
  reportObservedAt: "2026-10-03T00:00:00Z",
  issues: [],
};

function render(item: PositionRow) {
  return renderToStaticMarkup(
    <DataTable
      caption="Positions"
      columns={POSITION_COLUMNS}
      rows={[positionRow(item, "Asia/Shanghai")]}
    />,
  );
}

describe("contract details", () => {
  it("reuses the Catalog futures values without redundant labels", () => {
    const delivery: PositionRow = {
      ...position,
      platform: "binance",
      kind: "linear_delivery",
      baseAssetSymbol: "ETH",
      quoteAssetSymbol: "USDT",
      settlementAssetSymbol: "USDT",
      contractSize: "1",
      expiryAt: "2026-11-15T00:00:00Z",
    };
    const rows = contractDetailRows(delivery, "Asia/Shanghai");
    expect(rows.map((row) => row.label)).toEqual([
      "Base",
      "Quote",
      "Settle",
      "Expiry",
      "Contract size",
    ]);
    const html = renderToStaticMarkup(
      <>
        {rows.map((row) => (
          <span key={row.label}>{row.value}</span>
        ))}
      </>,
    );
    const text = html.replace(/<[^>]*>/g, "");
    expect(text).toContain("2026-11-15 08:00");
    expect(text).not.toContain("Asia/Shanghai");
    expect(text).toContain("1 ETH");
    expect(text).not.toContain("contract =");
  });
  it("keeps the Catalog columns without expiry rows for perpetual contracts", () => {
    const rows = contractDetailRows(position, "Asia/Shanghai");
    expect(rows.map((row) => row.label)).toEqual(["Base", "Quote", "Settle", "Contract size"]);
    const size = rows.find((row) => row.label === "Contract size");
    expect(renderToStaticMarkup(<>{size?.value}</>).replace(/<[^>]*>/g, "")).toBe("—");
  });
  it("exposes tiny contract sizes as ordinary decimals to screen readers", () => {
    const rows = contractDetailRows({
      ...position,
      kind: "linear_perpetual",
      contractSize: "0.000001",
    });
    const size = rows.find((row) => row.label === "Contract size");
    const html = renderToStaticMarkup(<>{size?.value}</>);
    expect(html).toContain('aria-hidden="true">0.0<sub');
    expect(html).toContain(">5</sub>1 BTC");
    expect(html).toContain(">0.000001 BTC</span>");
  });
});

describe("shared position cells", () => {
  it("uses the agreed inner columns, Both signs, settlement amounts, and timezone", () => {
    expect(POSITION_COLUMNS.map(({ key, header }) => [key, header])).toEqual([
      ["symbol", "Symbol"],
      ["side", "Side"],
      ["size", "Size"],
      ["entryPrice", "Entry price"],
      ["markPrice", "Mark price"],
      ["liquidationPrice", "Liquidation price"],
      ["unrealizedPnl", "Unrealized PnL"],
      ["margin", "Margin"],
      ["issues", "Issues"],
    ]);
    const row = positionRow(position, "Asia/Shanghai");
    for (const [key, expected] of Object.entries({
      side: "Both",
      size: "-200 USD",
      entryPrice: "—",
      markPrice: "50,000",
      liquidationPrice: "—",
      unrealizedPnl: "+0.000123457 BTC",
      margin: "0.002 BTC",
      issues: "—",
    })) {
      const html = renderToStaticMarkup(<>{row[key]}</>);
      expect(html.replace(/<[^>]*>/g, ""), key).toBe(expected);
    }
    // Keep one composition check; named cells own the values and their placement.
    expect(render(position)).toContain("-200 USD");
  });
  it("derives entry notional in USD for linear and inverse contracts", () => {
    expect(entryNotionalUsd({ ...position, entryPrice: null })).toBeNull();
    expect(entryNotionalUsd({ ...position, entryPrice: "50000" })).toBe("200");
    expect(
      entryNotionalUsd({
        ...position,
        kind: "linear_perpetual",
        size: "0.5",
        entryPrice: "1000",
      }),
    ).toBe("500");
  });
  it("gives hedged sides distinct row keys and preserves stale and issue badges", () => {
    const short: PositionRow = {
      ...position,
      positionKey: "BTC-USD-SWAP:short",
      positionMode: "hedged",
      size: "200",
      freshness: "stale",
      portfolioMargin: true,
      issues: [
        { code: "stale", detail: "Previous report." },
        { code: "position_notional_unknown", detail: "Missing price." },
      ],
    };
    const long: PositionRow = {
      ...short,
      positionKey: "BTC-USD-SWAP:long",
      side: "long",
    };
    const shortRow = positionRow(short, "Asia/Shanghai");
    const longRow = positionRow(long, "Asia/Shanghai");
    expect(shortRow.id).not.toBe(longRow.id);
    expect(renderToStaticMarkup(<>{shortRow.side}</>)).toContain("Short");
    expect(renderToStaticMarkup(<>{longRow.side}</>)).toContain("Long");
    const html = renderToStaticMarkup(<>{shortRow.issues}</>);
    expect(html).toContain("Stale");
    expect(html).toContain("1 issue");
  });
  it.each([
    ["cross", position, "0.002 BTC"],
    [
      "isolated",
      { ...position, marginSetting: "isolated" as const, marginBasis: "allocated" as const },
      "0.002 BTC",
    ],
    ["portfolio", { ...position, portfolioMargin: true }, "0.002 BTC"],
    ["unknown", { ...position, settlementMargin: null, portfolioMargin: true }, "—"],
  ])("shows only the margin amount in the closed %s cell", (_, item, expected) => {
    const cell = positionRow(item, "Asia/Shanghai").margin;
    const html = renderToStaticMarkup(<>{cell}</>);
    expect(html.replace(/<[^>]*>/g, "")).toBe(expected);
  });
});

describe("Liquidation price", () => {
  it("formats a reported price and derives the distance from the displayed Mark", () => {
    const item: PositionRow = {
      ...position,
      liquidationPrice: "48910",
      markPrice: "61280",
    };
    const html = renderToStaticMarkup(<>{positionRow(item).liquidationPrice}</>);
    expect(html.replace(/<[^>]*>/g, "")).toBe("48,910");
    expect(html).toContain(
      'aria-label="Liquidation price for BTC-USD-SWAP: 48,910. 20.19% below Mark"',
    );
    expect(liquidationPriceValue(item)?.toString()).toBe("48910");
    expect(liquidationDistance(item)).toEqual({ percent: "20.19%", direction: "below" });
    expect(liquidationPriceDescription(item)).toBe("20.19% below Mark");
  });
  it("reports above, at Mark, and no distance when Mark is unavailable", () => {
    const above: PositionRow = {
      ...position,
      liquidationPrice: "3215.6",
      markPrice: "2944.25",
    };
    expect(liquidationPriceDescription(above)).toBe("9.22% above Mark");
    const at: PositionRow = { ...position, liquidationPrice: "2944.25", markPrice: "2944.25" };
    expect(liquidationDistance(at)).toEqual({ percent: "0.00%", direction: "at" });
    expect(liquidationPriceDescription(at)).toBe("At Mark");
    expect(liquidationPriceDescription({ ...at, markPrice: null })).toBeNull();
    expect(liquidationPriceDescription({ ...at, markPrice: "0" })).toBeNull();
    const withoutMark = renderToStaticMarkup(
      <>
        {positionRow({ ...position, liquidationPrice: "48910", markPrice: null }).liquidationPrice}
      </>,
    );
    expect(withoutMark).not.toContain("<button");
    expect(withoutMark.replace(/<[^>]*>/g, "")).toBe("48,910");
  });
  it("treats zero, negative, and malformed prices as unavailable", () => {
    for (const value of ["0", "-1", "not-a-number", null]) {
      const item: PositionRow = { ...position, liquidationPrice: value };
      expect(liquidationPriceValue(item)).toBeNull();
      const html = renderToStaticMarkup(<>{positionRow(item).liquidationPrice}</>);
      expect(html.replace(/<[^>]*>/g, "")).toBe("—");
    }
  });
  it.each([
    [
      "Kraken",
      { ...position, platform: "kraken" as const },
      "Kraken reported no liquidation threshold for this position. A zero threshold is unavailable.",
    ],
    [
      "Binance PM",
      { ...position, platform: "binance" as const, portfolioMargin: true },
      "Binance portfolio margin reported no position liquidation price for this risk unit.",
    ],
    [
      "OKX PM",
      { ...position, platform: "okx" as const, portfolioMargin: true },
      "OKX portfolio margin does not provide a position liquidation price.",
    ],
    [
      "Bybit PM",
      { ...position, platform: "bybit" as const, portfolioMargin: true },
      "Bybit portfolio margin does not provide a position liquidation price.",
    ],
    [
      "Bybit cross",
      {
        ...position,
        platform: "bybit" as const,
        marginSetting: "cross" as const,
        portfolioMargin: false,
      },
      "Bybit reported no liquidation price; it omits the estimate when it falls outside the contract price limits.",
    ],
    [
      "cross",
      {
        ...position,
        platform: "okx" as const,
        marginSetting: "cross" as const,
        portfolioMargin: false,
      },
      "Cross margin uses shared collateral; the platform reported no position liquidation price.",
    ],
    [
      "isolated",
      {
        ...position,
        platform: "okx" as const,
        marginSetting: "isolated" as const,
        portfolioMargin: false,
      },
      "The platform reported no liquidation price for this position.",
    ],
  ])("explains the missing %s value", (_, item, expected) => {
    expect(liquidationPriceUnavailableReason(item)).toBe(expected);
    const html = renderToStaticMarkup(<>{positionRow(item).liquidationPrice}</>);
    expect(html.replace(/<[^>]*>/g, "")).toBe("—");
    expect(html).toContain(
      `aria-label="Liquidation price unavailable for BTC-USD-SWAP: ${expected}"`,
    );
  });
  it("names the compact visible header while exposing the full accessible column name", () => {
    const html = render(position);
    expect(html).toContain(">Liq. price</span></th>");
    expect(html).toContain('aria-label="Liquidation price"');
  });
});

describe("Margin mode and leverage", () => {
  it("combines the displayed multiplier, position setting, and account token", () => {
    expect(positionMarginDescription(position)).toBe("3x cross · MCM");
    expect(
      positionMarginDescription({
        ...position,
        marginSetting: "isolated",
        portfolioMargin: true,
        accountMarginMode: "okx_pm",
        reportedLeverage: "10",
        displayLeverage: "1.884999999999999999999999999999999",
      }),
    ).toBe("1.88x isolated · PM");
    expect(
      positionMarginDescription({ ...position, marginSetting: "isolated", displayLeverage: "0" }),
    ).toBe("0x isolated · MCM");
  });
  it("shows the account token for each supported regime", () => {
    expect(
      positionMarginDescription({
        ...position,
        platform: "binance",
        accountType: "um_futures",
        accountStructure: "binance_classic",
        accountMarginMode: null,
        displayLeverage: "5",
      }),
    ).toBe("5x cross · Classic");
    expect(
      positionMarginDescription({
        ...position,
        platform: "binance",
        accountType: "portfolio_margin",
        accountStructure: "binance_pm",
        accountMarginMode: null,
        displayLeverage: "5",
        reportedLeverage: "5",
      }),
    ).toBe("5x cross · PM");
    expect(
      positionMarginDescription({
        ...position,
        accountMarginMode: "okx_futures",
        displayLeverage: "3",
      }),
    ).toBe("3x cross · Futures");
    expect(
      positionMarginDescription({
        ...position,
        accountMarginMode: "okx_pm",
        displayLeverage: null,
      }),
    ).toBe("cross · PM");
    expect(
      positionMarginDescription({
        ...position,
        platform: "bybit",
        accountType: "unified",
        accountStructure: "bybit_uta_2_0",
        accountMarginMode: "bybit_cross",
        displayLeverage: "3",
      }),
    ).toBe("3x cross · MCM");
    expect(
      positionMarginDescription({
        ...position,
        platform: "bybit",
        accountType: "unified",
        accountStructure: "bybit_uta_2_0",
        accountMarginMode: "bybit_isolated",
        marginSetting: "isolated",
        displayLeverage: null,
      }),
    ).toBe("isolated · ISO");
    expect(
      positionMarginDescription({
        ...position,
        platform: "kraken",
        accountType: "main",
        accountStructure: "kraken_unified",
        accountMarginMode: null,
        displayLeverage: null,
      }),
    ).toBe("cross · Unified");
    expect(
      positionMarginDescription({
        ...position,
        platform: "kraken",
        accountType: "multi_m",
        accountStructure: "kraken_separate",
        accountMarginMode: null,
        marginSetting: "isolated",
        displayLeverage: "1.5",
      }),
    ).toBe("1.5x isolated · Classic");
  });
  it("omits only the unknown part of the disclosure", () => {
    expect(
      positionMarginDescription({ ...position, marginSetting: "isolated", displayLeverage: null }),
    ).toBe("isolated · MCM");
    expect(
      positionMarginDescription({ ...position, displayLeverage: null, reportedLeverage: "10" }),
    ).toBe("cross · MCM");
    expect(
      positionMarginDescription({
        ...position,
        platform: "bybit",
        accountType: "unified",
        accountStructure: "bybit_uta_2_0",
        accountMarginMode: "bybit_pm",
        marginSetting: null,
        displayLeverage: null,
      }),
    ).toBe("PM");
    expect(
      positionMarginDescription({
        ...position,
        accountStructure: "unknown_structure",
        accountMarginMode: null,
        displayLeverage: null,
      }),
    ).toBe("cross");
    expect(
      positionMarginDescription({
        ...position,
        accountStructure: "unknown_structure",
        accountMarginMode: null,
        marginSetting: null,
      }),
    ).toBe("margin mode unavailable");
  });
});

describe("single-coin leverage on Unrealized PnL", () => {
  const eligible: PositionRow = {
    ...position,
    kind: "linear_perpetual",
    side: "short",
    baseAssetSymbol: "BTC",
    quoteAssetSymbol: "USDT",
    settlementAssetSymbol: "USDT",
    unrealizedPnl: "-1000",
    singleCoinLeverageState: "computed",
    singleCoinLeverage: "1.32",
    singleCoinLeverageReason: null,
  };
  function cell(item: PositionRow, historical = false) {
    return renderToStaticMarkup(<>{positionRow(item, "UTC", historical).unrealizedPnl}</>);
  }

  it("wraps an eligible PnL value with an accessible dotted trigger", () => {
    const html = cell(eligible);
    expect(html).toContain("<button");
    expect(html).toContain(
      'aria-label="Unrealized PnL for BTC-USD-SWAP: -1,000 USDT. Single-coin leverage: 1.32x."',
    );
    expect(html.replace(/<[^>]*>/g, "")).toContain("-1,000 USDT");
  });

  it("retains the value text for infinite, negative, and unavailable states", () => {
    expect(
      cell({ ...eligible, singleCoinLeverageState: "infinite", singleCoinLeverage: null }),
    ).toContain("Single-coin leverage: ∞.");
    expect(cell({ ...eligible, singleCoinLeverage: "-2.35" })).toContain(
      "Single-coin leverage: -2.35x.",
    );
    const unavailable = cell({
      ...eligible,
      singleCoinLeverageState: "unavailable",
      singleCoinLeverage: null,
      singleCoinLeverageReason: "collateral_rate_unavailable",
    });
    expect(unavailable).toContain(
      "Unrealized PnL for BTC-USD-SWAP: -1,000 USDT. Single-coin leverage unavailable: Collateral rate unavailable.",
    );
  });

  it("does not invent a reason when the API reports none", () => {
    const unavailable = cell({
      ...eligible,
      singleCoinLeverageState: "unavailable",
      singleCoinLeverage: null,
      singleCoinLeverageReason: null,
    });
    expect(unavailable).toContain("Single-coin leverage unavailable.");
    expect(unavailable).not.toContain("Collateral rate unavailable");
  });

  it("leaves out-of-scope and historical rows as plain PnL text", () => {
    expect(cell({ ...eligible, singleCoinLeverageState: null })).not.toContain("<button");
    const historical = cell(eligible, true);
    expect(historical).not.toContain("<button");
    expect(historical).not.toContain("Single-coin leverage");
    expect(historical.replace(/<[^>]*>/g, "")).toContain("-1,000 USDT");
  });
});
