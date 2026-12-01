import { mockApi } from "./support/api";
import { sessionFixture } from "./support/session";
import { expect, test, type Page } from "@playwright/test";
import type {
  AccountReport,
  AccountValuation,
  IdentityList,
  Overview,
  PositionRow,
} from "../src/api/generated/types.gen";

const portfolioId = "00000000-0000-7000-8000-000000000001";
const cycleId = "00000000-0000-7000-8000-000000000003";
const observed = "2026-10-03T00:00:00Z";

type PlatformKey = "binance" | "okx" | "bybit" | "kraken";

type Leverages = Record<PlatformKey, string | null>;
type HighLeverage = Record<PlatformKey, boolean>;

const defaultLeverages: Leverages = {
  binance: "3.24",
  okx: "3.5",
  bybit: "3",
  kraken: "4",
};

const defaultHighLeverage: HighLeverage = {
  binance: true,
  okx: true,
  bybit: false,
  kraken: true,
};

function account(
  id: string,
  platform: string,
  accountType: string,
  accountName: string,
  identityName: string,
  realLeverage: string | null,
  highLeverage: boolean,
): AccountValuation {
  return {
    sourceReportId: `report-${id}`,
    reportId: `report-${id}`,
    accountId: id,
    accountName,
    accountType,
    identityId: `identity-${platform}`,
    identityName,
    platform,
    selected: true,
    status: "succeeded",
    method: "reported",
    freshness: "fresh",
    completeness: "complete",
    valueUsd: "100",
    reportObservedAt: observed,
    reportedEquityUsd: "100",
    adjustedEquityUsd: "100",
    availableEquityUsd: "80",
    initialMarginRatio: "0.1",
    maintenanceMarginRatio: "0.01",
    marginRatio: "4.2",
    realLeverage,
    highLeverage,
    omitted: [],
  };
}

function position(item: AccountValuation): PositionRow {
  return {
    displayLeverage: null,
    marginUnavailableCode: null,
    accountId: item.accountId,
    accountName: item.accountName,
    accountType: item.accountType,
    identityId: item.identityId,
    identityName: item.identityName,
    platform: item.platform,
    positionKey: `${item.accountId}:net`,
    futuresContractId: `${item.accountId}-contract`,
    futuresSymbol: "BTCUSDT",
    kind: "linear_perpetual",
    side: "long",
    positionMode: "one_way",
    sourceQuantity: "1",
    sourceQuantityUnit: "base",
    size: "1",
    sizeSymbol: "BTC",
    baseAssetSymbol: "BTC",
    quoteAssetSymbol: "USDT",
    settlementAssetSymbol: "USDT",
    contractSize: null,
    entryPrice: "100",
    markPrice: "100",
    liquidationPrice: null,
    unrealizedPnl: null,
    marginSetting: "cross",
    marginBasis: "initial",
    marginAssetSymbol: "USDT",
    reportedMargin: null,
    marginSource: null,
    reportedLeverage: null,
    settlementMargin: null,
    portfolioMargin: item.accountType === "portfolio_margin",
    notionalUsd: "100",
    freshness: "fresh",
    reportObservedAt: observed,
    issues: [],
  };
}

const identities: IdentityList = {
  items: [
    {
      id: "identity-binance",
      portfolioId,
      platform: "binance",
      displayName: "binance-main",
      accountStructure: "binance_pm",
      status: "enabled",
      connection: { status: "enabled", credentialsConfigured: true },
      accounts: [],
      version: 1,
      createdAt: observed,
      updatedAt: observed,
    },
  ],
};

type FixtureOptions = {
  leverages?: Partial<Leverages>;
  highLeverage?: Partial<HighLeverage>;
  leverageUnavailable?: boolean;
  threshold?: string;
};

async function fixture(page: Page, options: FixtureOptions = {}) {
  const leverages = { ...defaultLeverages, ...options.leverages };
  const highLeverage = options.leverageUnavailable
    ? { binance: false, okx: false, bybit: false, kraken: false }
    : { ...defaultHighLeverage, ...options.highLeverage };
  const unavailable = options.leverageUnavailable
    ? [
        {
          code: "leverage_unavailable",
          detail: "Real leverage could not be checked for every account at this valuation point.",
        },
      ]
    : [];
  const accounts = {
    binance: account(
      "00000000-0000-7000-8000-000000000011",
      "binance",
      "portfolio_margin",
      "Portfolio margin",
      "binance-main",
      options.leverageUnavailable ? null : leverages.binance,
      highLeverage.binance,
    ),
    okx: account(
      "00000000-0000-7000-8000-000000000012",
      "okx",
      "trading",
      "Trading",
      "okx-main",
      options.leverageUnavailable ? null : leverages.okx,
      highLeverage.okx,
    ),
    bybit: account(
      "00000000-0000-7000-8000-000000000013",
      "bybit",
      "unified",
      "Unified",
      "bybit-main",
      options.leverageUnavailable ? null : leverages.bybit,
      highLeverage.bybit,
    ),
    kraken: account(
      "00000000-0000-7000-8000-000000000014",
      "kraken",
      "main",
      "Main",
      "kraken-main",
      options.leverageUnavailable ? null : leverages.kraken,
      highLeverage.kraken,
    ),
  };
  const overview: Overview = {
    context: {
      portfolioId,
      timezone: "UTC",
      cycleId,
      evaluatedAt: observed,
    },
    leverageThreshold: options.threshold ?? "3",
    point: {
      cycleId,
      calculationVersion: 1,
      detailState: "full",
      evaluatedAt: observed,
      totalUsd: "400",
      completeness: "complete",
      accountCount: 4,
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
            id: "identity-binance",
            displayName: "binance-main",
            status: "enabled",
            connectionStatus: "enabled",
            valueUsd: "100",
            completeness: "complete",
            accounts: [accounts.binance],
          },
        ],
      },
      {
        platform: "okx",
        label: "OKX",
        valueUsd: "100",
        completeness: "complete",
        identities: [
          {
            id: "identity-okx",
            displayName: "okx-main",
            status: "enabled",
            connectionStatus: "enabled",
            valueUsd: "100",
            completeness: "complete",
            accounts: [accounts.okx],
          },
        ],
      },
      {
        platform: "bybit",
        label: "Bybit",
        valueUsd: "100",
        completeness: "complete",
        identities: [
          {
            id: "identity-bybit",
            displayName: "bybit-main",
            status: "enabled",
            connectionStatus: "enabled",
            valueUsd: "100",
            completeness: "complete",
            accounts: [accounts.bybit],
          },
        ],
      },
      {
        platform: "kraken",
        label: "Kraken",
        valueUsd: "100",
        completeness: "complete",
        identities: [
          {
            id: "identity-kraken",
            displayName: "kraken-main",
            status: "enabled",
            connectionStatus: "enabled",
            valueUsd: "100",
            completeness: "complete",
            accounts: [accounts.kraken],
          },
        ],
      },
    ],
    issues: unavailable,
  };
  const byId = new Map(Object.values(accounts).map((item) => [item.accountId, item]));
  const state = { accountRequests: 0 };

  await mockApi(
    page,
    sessionFixture({
      user: { username: "leverage-risk-check" },
      portfolio: { id: portfolioId, name: "Leverage risk check", timezone: "UTC" },
    }),
    async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname;
      if (path === "/api/v1/platforms") {
        return route.fulfill({ json: { items: [] } });
      }
      if (path === `/api/v1/portfolios/${portfolioId}/overview`) {
        return route.fulfill({ json: overview });
      }
      if (path === `/api/v1/portfolios/${portfolioId}/identities`) {
        return route.fulfill({ json: identities });
      }
      if (path.endsWith("/history-window")) {
        return route.fulfill({
          json: { context: overview.context, from: observed, to: observed },
        });
      }
      if (path.endsWith("/valuation-points/series")) {
        return route.fulfill({
          json: {
            context: overview.context,
            from: observed,
            to: observed,
            granularity: "raw",
            items: [],
          },
        });
      }
      if (path.endsWith("/report") && path.includes("/accounts/")) {
        state.accountRequests += 1;
        const accountId = path.split("/").at(-2) ?? "";
        const item = byId.get(accountId);
        if (item) {
          const report: AccountReport = {
            manualOverlay: null,
            context: overview.context,
            account: item,
            balances: [],
            positions: [position(item)],
            dualPositions: [],
            earnPositions: [],
            issues: [],
          };
          return route.fulfill({ json: report });
        }
      }
      return route.fallback();
    },
  );
  return state;
}

test("Overview warns at every level and reddens the expanded Real leverage chip", async ({
  page,
}) => {
  const state = await fixture(page);
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByRole("heading", { name: "Holdings tree", exact: true })).toBeVisible();
  await expect(page.locator('[data-leverage-warning="true"]')).toHaveCount(6);

  await expect(page.getByRole("button", { name: "Collapse Binance" })).toContainText(
    "High leverage",
  );
  await expect(page.getByRole("button", { name: "Collapse Bybit" })).not.toContainText(
    "High leverage",
  );
  await expect(page.getByRole("button", { name: "Collapse Binance" })).toHaveAccessibleDescription(
    /binance-main \/ Portfolio margin \(3\.24x\)/,
  );
  await expect(
    page.getByRole("button", { name: "Expand binance-main" }),
  ).toHaveAccessibleDescription(/High leverage in Portfolio margin \(3\.24x\)/);

  await page.getByRole("button", { name: "Expand binance-main" }).click();
  const account = page.getByRole("button", {
    name: "Expand balances and positions for Portfolio margin",
  });
  await expect(account).toContainText("High leverage");
  await expect(account).toHaveAccessibleDescription(
    /Real leverage 3\.24x is above 3x\. Add margin to reduce risk\./,
  );
  expect(state.accountRequests).toBe(0);

  await account.click();
  const chip = page.locator('[data-leverage-risk="true"]');
  await expect(chip).toHaveCount(1);
  await expect(chip).toContainText("Real leverage");
  await expect(chip).toContainText("3.24x");
  await expect(page.locator('[data-leverage-warning="true"]')).toHaveCount(7);
  expect(state.accountRequests).toBe(1);
});

test("Exactly 3x stays neutral and makes no warning claim", async ({ page }) => {
  await fixture(page, {
    leverages: { binance: "3", okx: "3", bybit: "3", kraken: "3" },
    highLeverage: { binance: false, okx: false, bybit: false, kraken: false },
  });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByRole("heading", { name: "Holdings tree", exact: true })).toBeVisible();
  await expect(page.locator('[data-leverage-warning="true"]')).toHaveCount(0);
  await expect(page.getByText("Leverage warnings could not be checked.")).toHaveCount(0);

  await page.getByRole("button", { name: "Expand binance-main" }).click();
  await page
    .getByRole("button", { name: "Expand balances and positions for Portfolio margin" })
    .click();
  const neutralChip = page.getByText("Real leverage", { exact: true }).locator("..");
  await expect(neutralChip).toContainText("3x");
  await expect(page.locator('[data-leverage-risk="true"]')).toHaveCount(0);
});

test("A flagged ratio above 3x warns even when the chip displays 3x", async ({ page }) => {
  await fixture(page, {
    leverages: { binance: "3.0001", okx: "3", bybit: "3", kraken: "3" },
    highLeverage: { binance: true, okx: false, bybit: false, kraken: false },
  });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.locator('[data-leverage-warning="true"]')).toHaveCount(2);
  await expect(page.getByRole("button", { name: "Collapse Binance" })).toHaveAccessibleDescription(
    /binance-main \/ Portfolio margin \(above 3x\)/,
  );
  await page.getByRole("button", { name: "Expand binance-main" }).click();
  const account = page.getByRole("button", {
    name: "Expand balances and positions for Portfolio margin",
  });
  await expect(account).toHaveAccessibleDescription(/Real leverage is above 3x/);
  await account.click();
  const chip = page.locator('[data-leverage-risk="true"]');
  await expect(chip).toHaveCount(1);
  await expect(chip).toContainText("3x");
});

test("A custom threshold names its own value in warning copy", async ({ page }) => {
  await fixture(page, {
    leverages: { binance: "5.0001", okx: "3", bybit: "3", kraken: "3" },
    highLeverage: { binance: true, okx: false, bybit: false, kraken: false },
    threshold: "5",
  });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByRole("button", { name: "Collapse Binance" })).toHaveAccessibleDescription(
    /binance-main \/ Portfolio margin \(above 5x\)/,
  );
  await page.getByRole("button", { name: "Expand binance-main" }).click();
  const account = page.getByRole("button", {
    name: "Expand balances and positions for Portfolio margin",
  });
  await expect(account).toHaveAccessibleDescription(
    /Real leverage is above 5x\. Add margin to reduce risk\./,
  );
});

test("A server flag stays authoritative when the ratio would exceed three", async ({ page }) => {
  await fixture(page, {
    leverages: { binance: "3.24", okx: "3", bybit: "3", kraken: "3" },
    highLeverage: { binance: false, okx: false, bybit: false, kraken: false },
  });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByRole("heading", { name: "Holdings tree", exact: true })).toBeVisible();
  await expect(page.locator('[data-leverage-warning="true"]')).toHaveCount(0);
  await expect(page.getByText("Leverage warnings could not be checked.")).toHaveCount(0);
});

test("An unavailable leverage check keeps the tree and shows the neutral status", async ({
  page,
}) => {
  await fixture(page, { leverageUnavailable: true });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByRole("heading", { name: "Holdings tree", exact: true })).toBeVisible();
  await expect(page.getByText("Leverage warnings could not be checked.")).toBeVisible();
  await expect(page.locator('[data-leverage-warning="true"]')).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Collapse Binance" })).toBeVisible();
});

test("The warning holds at 375px dark and 1280px light without overflow", async ({ page }) => {
  await fixture(page);
  for (const view of [
    { width: 375, height: 812, scheme: "dark" as const },
    { width: 1280, height: 800, scheme: "light" as const },
  ]) {
    await page.setViewportSize({ width: view.width, height: view.height });
    await page.emulateMedia({ colorScheme: view.scheme });
    await page.goto(`/p/${portfolioId}/overview`);

    await expect(page.locator('[data-leverage-warning="true"]')).toHaveCount(6);
    await expect
      .poll(() => page.evaluate(() => document.documentElement.dataset.resolvedTheme))
      .toBe(view.scheme);
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);
  }
});
