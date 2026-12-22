import { mockApi } from "./support/api";
import { sessionFixture } from "./support/session";
import { expect, test, type Page } from "@playwright/test";
import type {
  AccountReport,
  AccountValuation,
  IdentityList,
  Overview,
  PositionRow,
  RiskFactor,
  RiskLevel,
} from "../src/api/generated/types.gen";

const portfolioId = "00000000-0000-7000-8000-000000000001";
const cycleId = "00000000-0000-7000-8000-000000000003";
const observed = "2026-10-03T00:00:00Z";

type PlatformKey = "binance" | "okx" | "bybit" | "kraken";
type Levels = Record<PlatformKey, RiskLevel>;

const leverages: Record<PlatformKey, string> = {
  binance: "3.24",
  okx: "3.5",
  bybit: "1.2",
  kraken: "4",
};

const defaultLevels: Levels = {
  binance: "HIGH",
  okx: "HIGH",
  bybit: "NORMAL",
  kraken: "HIGH",
};

function factorsFor(level: RiskLevel, leverage: string): RiskFactor[] {
  if (level === "NORMAL") return [];
  if (level === "HIGH") {
    return [{ metric: "REAL_LEVERAGE", value: leverage, level: "HIGH", threshold: "3" }];
  }
  return [
    { metric: "MAINTENANCE_MARGIN_RATIO", value: "0.03", level: "MEDIUM", threshold: "0.025" },
  ];
}

function account(
  id: string,
  platform: string,
  accountType: string,
  accountName: string,
  identityName: string,
  level: RiskLevel,
  leverage: string,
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
    realLeverage: leverage,
    riskLevel: level,
    riskFactors: factorsFor(level, leverage),
    omitted: [],
  };
}

function position(item: AccountValuation): PositionRow {
  return {
    displayLeverage: null,
    singleCoinLeverageState: null,
    singleCoinLeverage: null,
    singleCoinLeverageReason: null,
    marginUnavailableCode: null,
    accountId: item.accountId,
    accountName: item.accountName,
    accountType: item.accountType,
    accountStructure:
      item.platform === "binance"
        ? item.accountType === "portfolio_margin"
          ? "binance_pm"
          : "binance_classic"
        : item.platform === "okx"
          ? "okx_unified"
          : item.platform === "bybit"
            ? "bybit_uta_2_0"
            : "kraken_unified",
    accountMarginMode: item.platform === "okx" ? "okx_mcm" : null,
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
  levels?: Partial<Levels>;
  unavailable?: boolean;
  unrated?: boolean;
};

async function fixture(page: Page, options: FixtureOptions = {}) {
  const levels: Levels = { ...defaultLevels, ...options.levels };
  if (options.unavailable) {
    for (const key of Object.keys(levels) as PlatformKey[]) levels[key] = "NORMAL";
  }
  const accounts = {
    binance: account(
      "00000000-0000-7000-8000-000000000011",
      "binance",
      "portfolio_margin",
      "Portfolio margin",
      "binance-main",
      levels.binance,
      leverages.binance,
    ),
    okx: account(
      "00000000-0000-7000-8000-000000000012",
      "okx",
      "trading",
      "Trading",
      "okx-main",
      levels.okx,
      leverages.okx,
    ),
    bybit: account(
      "00000000-0000-7000-8000-000000000013",
      "bybit",
      "unified",
      "Unified",
      "bybit-main",
      levels.bybit,
      leverages.bybit,
    ),
    kraken: account(
      "00000000-0000-7000-8000-000000000014",
      "kraken",
      "main",
      "Main",
      "kraken-main",
      levels.kraken,
      leverages.kraken,
    ),
  };
  if (options.unrated) {
    accounts.bybit.riskLevel = null;
    accounts.bybit.riskFactors = [];
    accounts.bybit.realLeverage = null;
    accounts.bybit.adjustedEquityUsd = null;
  }
  const issues: Overview["issues"] = [];
  if (options.unavailable) {
    issues.push({
      code: "risk_unavailable",
      detail: "Real leverage could not be checked for every account at this valuation point.",
    });
  }
  if (options.unrated) {
    issues.push({
      code: "risk_unrated",
      detail:
        "Risk could not be rated for 1 account: Bybit / bybit-main / Unified (adjusted equity is unavailable).",
    });
  }
  const overview: Overview = {
    context: {
      portfolioId,
      timezone: "UTC",
      cycleId,
      evaluatedAt: observed,
    },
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
    issues,
  };
  const byId = new Map(Object.values(accounts).map((item) => [item.accountId, item]));
  const state = { accountRequests: 0 };

  await mockApi(
    page,
    sessionFixture({
      user: { username: "risk-level-check" },
      portfolio: { id: portfolioId, name: "Risk level check", timezone: "UTC" },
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
            loans: [],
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

test("Overview badges HIGH accounts and explains the reached threshold", async ({ page }) => {
  const state = await fixture(page);
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByRole("heading", { name: "Holdings tree", exact: true })).toBeVisible();
  await expect(page.getByText("3 accounts at high risk")).toBeVisible();
  await expect(page.getByRole("button", { name: "Collapse Binance" })).toContainText("High risk");
  await expect(page.getByRole("button", { name: "Collapse Bybit" })).not.toContainText("High risk");
  await expect(page.getByRole("button", { name: "Collapse Binance" })).toHaveAccessibleDescription(
    /binance-main \/ Portfolio margin \(high risk: real leverage 3\.24x\)/,
  );

  await page.getByRole("button", { name: "Expand binance-main" }).click();
  const account = page.getByRole("button", {
    name: "Expand balances and positions for Portfolio margin",
  });
  await expect(account).toContainText("High risk");
  await expect(account).toHaveAccessibleDescription(/High risk in Portfolio margin/);
  expect(state.accountRequests).toBe(0);

  await account.click();
  const chip = page.locator('[data-risk-level="HIGH"]').filter({ hasText: "Real leverage" });
  await expect(chip).toHaveCount(1);
  await expect(chip).toContainText("Real leverage");
  await expect(chip).toContainText("3.24x");
  await expect(page.getByText("Real leverage 3.24x at or above 3x")).toBeVisible();
  await expect(
    page.locator("p").filter({ hasText: "Add margin or reduce position size." }).first(),
  ).toBeVisible();
  expect(state.accountRequests).toBe(1);
});

test("A MEDIUM account is badged but keeps the watch advice", async ({ page }) => {
  await fixture(page, { levels: { bybit: "MEDIUM" } });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByText("3 accounts at high risk · 1 account at medium risk")).toBeVisible();
  await expect(page.getByRole("button", { name: "Collapse Bybit" })).toContainText("Medium risk");
  await page.getByRole("button", { name: "Expand bybit-main" }).click();
  await page.getByRole("button", { name: "Expand balances and positions for Unified" }).click();
  await expect(page.getByText("Watch this account; no action is required yet.")).toBeVisible();
});

test("NORMAL accounts stay neutral", async ({ page }) => {
  await fixture(page, { levels: { binance: "NORMAL", okx: "NORMAL", kraken: "NORMAL" } });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByRole("heading", { name: "Holdings tree", exact: true })).toBeVisible();
  await expect(page.locator("[data-risk-level]")).toHaveCount(0);
  await expect(page.getByText(/accounts at high risk/)).toHaveCount(0);

  await page.getByRole("button", { name: "Expand binance-main" }).click();
  await page
    .getByRole("button", { name: "Expand balances and positions for Portfolio margin" })
    .click();
  await expect(page.locator("[data-risk-level]")).toHaveCount(0);
});

test("The server level stays authoritative when the ratio is high", async ({ page }) => {
  await fixture(page, { levels: { binance: "NORMAL", okx: "NORMAL", kraken: "NORMAL" } });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByRole("button", { name: "Collapse Binance" })).not.toContainText(
    "High risk",
  );
  await expect(page.getByText(/high risk/)).toHaveCount(0);
});

test("An unrated account is named without a badge", async ({ page }) => {
  await fixture(page, { unrated: true });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(
    page
      .getByText(
        "Risk could not be rated for 1 account: Bybit / bybit-main / Unified (adjusted equity is unavailable).",
      )
      .first(),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Collapse Bybit" })).not.toContainText("High risk");
});

test("An unavailable check keeps the tree and shows the neutral status", async ({ page }) => {
  await fixture(page, { unavailable: true });
  await page.goto(`/p/${portfolioId}/overview`);

  await expect(page.getByRole("heading", { name: "Holdings tree", exact: true })).toBeVisible();
  await expect(page.getByText("Risk could not be checked for every account.")).toBeVisible();
  await expect(page.locator("[data-risk-level]")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Collapse Binance" })).toBeVisible();
});

test("Risk badges hold at 375px dark and 1280px light without overflow", async ({ page }) => {
  await fixture(page);
  for (const view of [
    { width: 375, height: 812, scheme: "dark" as const },
    { width: 1280, height: 800, scheme: "light" as const },
  ]) {
    await page.setViewportSize({ width: view.width, height: view.height });
    await page.emulateMedia({ colorScheme: view.scheme });
    await page.goto(`/p/${portfolioId}/overview`);

    await expect(page.locator('[data-risk-level="HIGH"]').first()).toBeVisible();
    await expect
      .poll(() => page.evaluate(() => document.documentElement.dataset.resolvedTheme))
      .toBe(view.scheme);
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);
  }
});
