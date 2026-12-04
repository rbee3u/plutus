import { mockApi } from "./support/api";
import { sessionFixture } from "./support/session";
import { expect, test, type Page } from "@playwright/test";
import type { ExposureDetail, ExposureList } from "../src/api/generated/types.gen";

const portfolioId = "00000000-0000-7000-8000-000000000001";
const binanceIdentity = "00000000-0000-7000-8000-000000000002";
const binanceAccount = "00000000-0000-7000-8000-000000000003";

const list: ExposureList = {
  context: {
    portfolioId,
    cycleId: "00000000-0000-7000-8000-000000000010",
    evaluatedAt: "2026-11-24T02:30:00Z",
    timezone: "Asia/Shanghai",
  },
  summary: {
    assetCount: 6,
    longCount: 2,
    shortCount: 1,
    flatCount: 1,
    partialCount: 1,
    unknownCount: 1,
    stablecoinValueUsd: "1000",
    nonStablecoinValueUsd: "39005.2",
    totalValueUsd: "40005.2",
    unpricedAssetCount: 1,
    unpricedAssetSymbols: ["LINK"],
    stablecoinSymbols: ["USDT"],
    completeness: "incomplete",
    freshness: "stale",
  },
  coverage: {
    complete: false,
    missingAccountIds: ["00000000-0000-7000-8000-000000000099"],
    missingAccountCount: 1,
    staleAccountCount: 1,
    excludedAssetCount: 1,
    unattributedPositionCount: 0,
  },
  items: [
    {
      canonicalAssetSymbol: "BTC",
      platformSymbols: ["BTC", "XBT"],
      netQuantity: "0.5",
      state: "complete",
      priceUsd: "68000",
      priceSource: "spot",
      priceSourceSymbol: "BTC",
      priceSourcePlatform: "binance",
      valueUsd: "34000",
      platformCount: 2,
      identityCount: 2,
      accountCount: 2,
      unknownAccountCount: 0,
      freshness: "fresh",
      issues: [],
    },
    {
      canonicalAssetSymbol: "DOGE",
      platformSymbols: ["DOGE"],
      netQuantity: "12000",
      state: "partial",
      priceUsd: "0.1421",
      priceSource: "spot",
      priceSourceSymbol: "DOGE",
      priceSourcePlatform: "binance",
      valueUsd: "1705.2",
      platformCount: 2,
      identityCount: 2,
      accountCount: 2,
      unknownAccountCount: 1,
      freshness: "fresh",
      issues: [
        {
          code: "exposure_unknown_position",
          accountId: binanceAccount,
          accountName: "Unified",
          symbol: "DOGE",
          detail: "position inputs unavailable",
        },
      ],
    },
    {
      canonicalAssetSymbol: "ETH",
      platformSymbols: ["ETH"],
      netQuantity: "-1",
      state: "complete",
      priceUsd: "3300",
      priceSource: "spot",
      priceSourceSymbol: "ETH",
      priceSourcePlatform: "binance",
      valueUsd: "-3300",
      platformCount: 1,
      identityCount: 1,
      accountCount: 1,
      unknownAccountCount: 0,
      freshness: "fresh",
      issues: [],
    },
    {
      canonicalAssetSymbol: "AVAX",
      platformSymbols: ["AVAX"],
      netQuantity: "0",
      state: "complete",
      priceUsd: "34.2",
      priceSource: "spot",
      priceSourceSymbol: "AVAX",
      priceSourcePlatform: "binance",
      valueUsd: "0",
      platformCount: 1,
      identityCount: 1,
      accountCount: 1,
      unknownAccountCount: 0,
      freshness: "fresh",
      issues: [],
    },
    {
      canonicalAssetSymbol: "USDT",
      platformSymbols: ["USDT"],
      netQuantity: "1000",
      state: "complete",
      priceUsd: "1",
      priceSource: "spot",
      priceSourceSymbol: "USDT",
      priceSourcePlatform: "binance",
      valueUsd: "1000",
      platformCount: 1,
      identityCount: 1,
      accountCount: 1,
      unknownAccountCount: 0,
      freshness: "stale",
      issues: [],
    },
    {
      canonicalAssetSymbol: "LINK",
      platformSymbols: ["LINK"],
      netQuantity: null,
      state: "unknown",
      priceUsd: null,
      priceSource: null,
      priceSourceSymbol: null,
      priceSourcePlatform: null,
      valueUsd: null,
      platformCount: 1,
      identityCount: 1,
      accountCount: 1,
      unknownAccountCount: 1,
      freshness: "fresh",
      issues: [
        {
          code: "exposure_unknown_position",
          accountId: binanceAccount,
          accountName: "Unified",
          symbol: "LINK",
          detail: "position inputs unavailable",
        },
      ],
    },
  ],
  page: { kind: "offset", offset: 0, limit: 50, total: 6 },
  issues: [
    {
      code: "missing",
      detail:
        "No compatible successful account report supplies holdings for the filtered exposure total.",
      accountId: "00000000-0000-7000-8000-000000000099",
      accountName: "Bybit never collected",
    },
    {
      code: "stale",
      detail:
        "The account report failed this cycle; the previous successful report is carried forward.",
      accountId: "00000000-0000-7000-8000-000000000098",
      accountName: "Binance delayed reports",
    },
  ],
};

const detail: ExposureDetail = {
  context: list.context,
  canonicalAssetSymbol: "BTC",
  platformSymbols: ["BTC", "XBT"],
  netQuantity: "0.5",
  state: "complete",
  accountCount: 2,
  unknownAccountCount: 0,
  freshness: "fresh",
  coverage: list.coverage,
  contributions: [
    {
      platform: "binance",
      platformLabel: "Binance",
      identityId: binanceIdentity,
      identityName: "main",
      accountId: binanceAccount,
      accountName: "Spot",
      accountType: "spot",
      accountStructure: "binance_classic",
      assetSymbol: "BTC",
      quantity: "0.3",
      state: "complete",
      contractOnly: false,
      freshness: "fresh",
      reportObservedAt: "2026-11-24T02:29:00Z",
      issues: [],
    },
    {
      platform: "bybit",
      platformLabel: "Bybit",
      identityId: "00000000-0000-7000-8000-000000000004",
      identityName: "main",
      accountId: "00000000-0000-7000-8000-000000000005",
      accountName: "Unified",
      accountType: "unified",
      accountStructure: "bybit_uta_2_0",
      assetSymbol: "BTC",
      quantity: "0.2",
      state: "complete",
      contractOnly: true,
      freshness: "fresh",
      reportObservedAt: "2026-11-24T02:29:00Z",
      issues: [],
    },
  ],
  issues: [],
};

async function fixture(page: Page) {
  await mockApi(
    page,
    sessionFixture({
      user: { username: "exposure" },
      portfolio: { id: portfolioId, name: "Exposure", timezone: "Asia/Shanghai" },
    }),
    async (route) => {
      const url = new URL(route.request().url());
      const path = url.pathname;
      if (path === "/api/v1/platforms") {
        return route.fulfill({
          json: {
            items: [
              { id: "binance", name: "Binance", accountStructures: [] },
              { id: "bybit", name: "Bybit", accountStructures: [] },
            ],
          },
        });
      }
      if (path.endsWith("/identities")) {
        return route.fulfill({
          json: {
            items: [
              {
                id: binanceIdentity,
                platform: "binance",
                displayName: "main",
                status: "enabled",
                accounts: [],
                connection: { status: "enabled" },
              },
              {
                id: "00000000-0000-7000-8000-000000000004",
                platform: "bybit",
                displayName: "main",
                status: "enabled",
                accounts: [],
                connection: { status: "enabled" },
              },
            ],
          },
        });
      }
      if (path === `/api/v1/portfolios/${portfolioId}/exposure`) {
        return route.fulfill({ json: list });
      }
      if (path === `/api/v1/portfolios/${portfolioId}/exposure/BTC`) {
        return route.fulfill({ json: detail });
      }
      return route.fallback();
    },
  );
}

test("Exposure shares one filterable header between summary and contribution rows", async ({
  page,
}) => {
  await fixture(page);
  await page.goto(`/p/${portfolioId}/risk/exposure`);
  await page.setViewportSize({ width: 1280, height: 960 });
  await expect(page.getByRole("heading", { name: "Risk", exact: true })).toBeVisible();

  const riskTabs = page.getByRole("navigation", { name: "Risk views" });
  await expect(riskTabs.getByRole("link")).toHaveText(["Exposure", "Config"]);
  await expect(riskTabs.getByRole("link", { name: "Exposure", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(page.getByText("PORTFOLIO GROSS EXPOSURE", { exact: true })).toBeVisible();
  await expect(
    page.getByText("6 assets · 2 long · 1 short · 1 flat", { exact: true }),
  ).toBeVisible();
  await expect(page.getByText("Stablecoins", { exact: true })).toBeVisible();
  await expect(page.getByText("Non-stablecoins", { exact: true })).toBeVisible();
  await expect(page.getByText("Total", { exact: true })).toBeVisible();
  await expect(page.getByText("$1,000", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("$39,005.2", { exact: true })).toBeVisible();
  await expect(page.getByText("$40,005.2", { exact: true })).toBeVisible();
  await expect(page.getByText("1 partial", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("1 unknown", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Incomplete", { exact: true })).toBeVisible();
  await expect(page.getByText("Stale", { exact: true }).first()).toBeVisible();
  await expect(page.getByRole("columnheader")).toHaveText([
    "Asset",
    "Platform",
    "Identity",
    "Account",
    "Net exposure",
    "Price (USD)",
    "Value (USD)",
    "Issues",
  ]);
  await expect(page.getByRole("row")).toHaveCount(7);
  await expect(page.getByRole("row").filter({ hasText: "ETH" })).toContainText("-$3,300");
  await expect(page.getByText("Partial", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Unknown", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Flat", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Known totals may omit their holdings.")).toBeVisible();
  await expect(page.getByText("1 excluded asset omitted")).toBeVisible();

  await page.getByRole("button", { name: "Expand BTC contributions" }).click();
  await expect(page.getByRole("row")).toHaveCount(9);
  const rightEdges = await page.evaluate(() => {
    const textRight = (element: Element) => {
      const range = document.createRange();
      range.selectNodeContents(element);
      return Math.round(range.getBoundingClientRect().right * 10) / 10;
    };
    const headerIconRight = (column: number) => {
      const svgs = document.querySelectorAll(`thead th:nth-child(${column}) button svg`);
      const icon = svgs[svgs.length - 1];
      return icon ? Math.round(icon.getBoundingClientRect().right * 10) / 10 : 0;
    };
    const rows = [...document.querySelectorAll<HTMLTableRowElement>("tbody tr")];
    const btc = rows.find((row) => row.cells[0]?.textContent?.includes("BTC"));
    const binance = rows.find((row) => row.cells[1]?.textContent === "Binance");
    if (!btc || !binance) throw new Error("exposure rows missing");
    return {
      platform: {
        header: headerIconRight(2),
        count: textRight(btc.cells[1]),
        detail: textRight(binance.cells[1]),
      },
      account: {
        header: textRight(document.querySelector("thead th:nth-child(4)")!),
        count: textRight(btc.cells[3]),
        detail: textRight(binance.cells[3]),
      },
    };
  });
  for (const column of [rightEdges.platform, rightEdges.account]) {
    expect(Math.abs(column.header - column.count)).toBeLessThanOrEqual(1.5);
    expect(Math.abs(column.detail - column.count)).toBeLessThanOrEqual(1.5);
  }
  const bybit = page.locator("tbody tr").filter({ hasText: "Bybit" });
  await expect(bybit).toContainText("main");
  await expect(bybit).toContainText("Unified");
  await expect(bybit).toContainText("0.2");
  await expect(bybit).toContainText("$13,600");
  await expect(bybit).toContainText("Contract only");
  const binance = page.locator("tbody tr").filter({ hasText: "Binance" });
  await expect(binance).toContainText("Spot");
  await expect(binance).toContainText("0.3");
  await expect(binance).toContainText("$20,400");
  await expect(page.getByText("$34,000", { exact: true })).toBeVisible();

  // Asset, Platform, and Identity are the only filterable headers. Account and
  // Issues are display columns; Identity stays plain until Platform is chosen.
  await expect(page.getByRole("button", { name: /Filter identity/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /Filter account/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /Filter issues/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /Search asset/ })).toBeVisible();
  await page.getByRole("button", { name: /Filter platform/ }).click();
  await page.getByRole("option", { name: "Bybit" }).click();
  await expect(page).toHaveURL(/platform=bybit/);
  await expect(page.getByText("FILTERED GROSS EXPOSURE", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: /Filter platform: Bybit/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /Filter identity/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /Filter identity/ })).toHaveAttribute(
    "aria-expanded",
    "false",
  );

  await page.getByRole("button", { name: "How it works" }).click();
  await expect(page.getByRole("dialog")).toContainText(
    "Portfolio exposure is the signed coin quantity",
  );
  await expect(page.getByRole("dialog")).toContainText("Options are not collected");
  await expect(page.getByRole("dialog")).toContainText(
    "The three USD amounts are a gross display composition",
  );
  await expect(page.getByRole("dialog")).toContainText("This view classifies: USDT");
  await page.keyboard.press("Escape");
});

test("Exposure keeps the shared header on mobile and scrolls the table, not the page", async ({
  page,
}) => {
  await fixture(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/p/${portfolioId}/risk/exposure`);
  await expect(page.getByRole("table")).toHaveCount(1);
  await expect(page.getByText("PORTFOLIO GROSS EXPOSURE", { exact: true })).toBeVisible();
  await expect(page.getByText("Stablecoins", { exact: true })).toBeVisible();
  await expect(page.getByText("Non-stablecoins", { exact: true })).toBeVisible();
  await expect(page.getByText("Total", { exact: true })).toBeVisible();
  const tableOverflows = await page.locator("table").evaluate((table) => {
    const wrap = table.parentElement;
    return wrap ? table.getBoundingClientRect().width > wrap.clientWidth : false;
  });
  expect(tableOverflows).toBe(true);
  await page.getByRole("button", { name: "Expand BTC contributions" }).click();
  const assetLine = await page.evaluate(() => {
    const button = document.querySelector(
      'button[aria-label="Collapse BTC contributions"], button[aria-label="Expand BTC contributions"]',
    );
    const symbol = button?.nextElementSibling;
    if (!button || !symbol) return false;
    const buttonBox = button.getBoundingClientRect();
    const symbolBox = symbol.getBoundingClientRect();
    return (
      Math.abs(buttonBox.top + buttonBox.height / 2 - (symbolBox.top + symbolBox.height / 2)) < 2
    );
  });
  expect(assetLine).toBe(true);
  const bybit = page.locator("tbody tr").filter({ hasText: "Bybit" });
  await expect(bybit).toContainText("Unified");
  await expect(bybit).toContainText("Contract only");
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
});
