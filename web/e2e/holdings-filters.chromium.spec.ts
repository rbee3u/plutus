import { mockApi } from "./support/api";
import { sessionFixture } from "./support/session";
import { expect, test, type Page } from "@playwright/test";
import type {
  ManualBalanceState,
  BalanceRow,
  Issue,
  EarnPositionRow,
  DualPositionRow,
  LoanPositionRow,
} from "../src/api/generated/types.gen";

test.use({ hasTouch: true });

const portfolioId = "00000000-0000-7000-8000-000000000001";
const bn = "00000000-0000-7000-8000-000000000002";
const ok = "00000000-0000-7000-8000-000000000003";
const archived = "00000000-0000-7000-8000-000000000004";

const earn: EarnPositionRow = {
  accountId: "earn",
  accountName: "Earn",
  accountType: "earn",
  identityId: bn,
  identityName: "main",
  platform: "binance",
  positionKey: "multi",
  productRef: "pool",
  productName: "Example pool",
  type: "on_chain",
  granularity: "position",
  amountBasis: "principal",
  assets: [
    { assetSymbol: "ETH", canonicalAssetSymbol: "AETH", amount: "1" },
    { assetSymbol: "USDT", amount: "10" },
  ],
  rates: [
    {
      upper: null,
      value: "0.04",
      kind: "apy",
      qualifier: "estimated",
      label: "Estimated APY",
    },
  ],
  rewards: [
    { assetSymbol: "USDT", amount: "0.2", kind: "cumulative" },
    { assetSymbol: "COMP", amount: "0.1", kind: "estimated" },
  ],
  details: [{ label: "Estimated redemption settlement", at: "2026-10-06T00:00:00Z" }],
  status: "Redeeming",
  freshness: "stale",
  reportObservedAt: "2026-10-03T00:00:00Z",
  issues: [
    { code: "stale", detail: "Earn read failed; previous report retained." },
    { code: "earn_metadata_unavailable", detail: "Additional rate unavailable." },
  ],
};

const loans: LoanPositionRow[] = [
  {
    accountId: "loans-binance",
    accountName: "Loans",
    accountType: "loans",
    identityId: bn,
    identityName: "main",
    platform: "binance",
    positionKey: "USDT/BTC",
    loanAssets: [{ assetSymbol: "USDT", amount: "16250" }],
    collateralAssets: [{ assetSymbol: "BTC", amount: "0.5" }],
    ltv: "0.5",
    marginCallLtv: "0.75",
    liquidationLtv: "0.83",
    freshness: "fresh",
    reportObservedAt: "2026-12-09T02:36:13Z",
    issues: [],
  },
  {
    accountId: "loans-okx",
    accountName: "Loans",
    accountType: "loans",
    identityId: ok,
    identityName: "main",
    platform: "okx",
    positionKey: "ord-demo-1",
    loanAssets: [
      { assetSymbol: "USDT", amount: "8000" },
      { assetSymbol: "USDC", amount: "2000" },
    ],
    collateralAssets: [
      { assetSymbol: "BTC", amount: "0.3" },
      { assetSymbol: "ETH", amount: "1.84" },
    ],
    ltv: null,
    marginCallLtv: "0.7374",
    liquidationLtv: "0.8374",
    freshness: "fresh",
    reportObservedAt: "2026-12-09T02:37:57Z",
    issues: [{ code: "loan_ltv_missing", detail: "The platform did not report an LTV." }],
  },
];

test("Earn keeps multiasset products and accessible details on mobile", async ({ page }) => {
  const state = await fixture(page);
  state.earns = [earn];
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/p/${portfolioId}/holdings/earn`);
  await expect(page.getByRole("columnheader")).toHaveText([
    /Platform/,
    /Identity/,
    "Asset",
    "Type",
    "Maturity",
    "Rate",
    "Amount",
    "Rewards",
    "Subscribed",
    "Status",
    "Issues",
  ]);
  await expect(page.getByRole("row")).toHaveCount(2);
  await expect(
    page
      .getByRole("table", { name: "Earn positions", exact: true })
      .getByText("1 ETH", { exact: true }),
  ).toBeVisible();
  await expect(page.getByText("Canonical asset: AETH", { exact: true })).toBeVisible();
  const details = page.getByRole("button", { name: /Product details for ETH.*multi/ });
  await details.tap();
  await expect(page.getByRole("tooltip")).toContainText("Example pool");
  await expect(page.getByRole("tooltip")).toContainText("2026-10-06 08:00");
  await page.keyboard.press("Escape");
  const issues = page.getByRole("button", { name: /Data issues for ETH.*multi/ });
  await issues.focus();
  await expect(page.getByRole("tooltip")).toContainText("Additional rate unavailable.");
  await page.keyboard.press("Escape");
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
  expect(state.mutations).toHaveLength(0);
});

test("Earn remembers its own asset search", async ({ page }) => {
  const state = await fixture(page);
  state.earns = [earn];
  await page.goto(`/p/${portfolioId}/holdings/earn?symbol=eth`);
  await page.getByRole("link", { name: "Futures", exact: true }).click();
  await expect(page).toHaveURL(`/p/${portfolioId}/holdings/futures`);
  await page.getByRole("link", { name: "Earn", exact: true }).click();
  await expect(page).toHaveURL(`/p/${portfolioId}/holdings/earn?symbol=eth`);
  await page.reload();
  await expect(page.getByRole("button", { name: "Filter asset: eth" })).toBeVisible();
});

test("Loans keeps multiasset positions and reported LTV on mobile", async ({ page }) => {
  const state = await fixture(page);
  state.total = 2;
  state.loans = loans;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/p/${portfolioId}/holdings/loans`);
  await expect(page.getByRole("columnheader")).toHaveText([
    /Platform/,
    "Identity",
    "Account",
    "Loan amount",
    /Loan asset/,
    "Collateral amount",
    "Collateral asset",
    "LTV",
    "Margin call LTV",
    "Liquidation LTV",
    "Issues",
  ]);
  await expect(page.getByRole("row")).toHaveCount(3);
  await expect(page.getByText("2 platforms · Binance, OKX", { exact: true })).toBeVisible();
  const table = page.getByRole("table", { name: "Loan positions", exact: true });
  for (const text of ["16,250", "0.5", "50%", "75%", "83%", "8,000", "2,000", "0.3", "1.84"]) {
    await expect(table.getByText(text, { exact: true }).first()).toBeVisible();
  }
  await expect(table.getByText("—", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("1 issue", { exact: true })).toBeVisible();
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
  expect(state.mutations).toHaveLength(0);
});

test("Loans uses single-line headers and content-sized desktop columns", async ({ page }) => {
  const state = await fixture(page);
  state.total = 2;
  state.loans = loans;
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`/p/${portfolioId}/holdings/loans`);
  const table = page.getByRole("table", { name: "Loan positions", exact: true });
  await expect(table.getByText("16,250", { exact: true })).toBeVisible();
  await expect(table.getByRole("columnheader")).toHaveText([
    /Platform/,
    "Identity",
    "Account",
    "Loan amount",
    /Loan asset/,
    "Collateral amount",
    "Collateral asset",
    "LTV",
    "Margin call LTV",
    "Liquidation LTV",
    "Issues",
  ]);
  const layout = await table.evaluate((node) => {
    const wrap = node.parentElement!;
    const headers = [...node.querySelectorAll("thead th")];
    const cells = [...node.querySelectorAll("tbody td")];
    return {
      tableWidth: node.getBoundingClientRect().width,
      wrapWidth: wrap.clientWidth,
      wrapScrollWidth: wrap.scrollWidth,
      headers: headers.map((header) => ({
        text: (header as HTMLElement).innerText,
        width: header.getBoundingClientRect().width,
        scrollWidth: header.scrollWidth,
        clientWidth: header.clientWidth,
        align: getComputedStyle(header).textAlign,
        paddingLeft: getComputedStyle(header).paddingLeft,
      })),
      cellAligns: cells.map((cell) => getComputedStyle(cell).textAlign),
      cellPaddingLefts: cells.map((cell) => getComputedStyle(cell).paddingLeft),
    };
  });
  expect(layout.tableWidth).toBe(layout.wrapWidth);
  expect(layout.wrapScrollWidth).toBe(layout.wrapWidth);
  const expectedWidths = [97, 85, 82, 99, 138, 127, 142, 48, 114, 114, 112];
  const aligns = [
    "start",
    "start",
    "start",
    "end",
    "start",
    "end",
    "start",
    "end",
    "end",
    "end",
    "start",
  ];
  const headerPads = [
    "12px",
    "12px",
    "12px",
    "12px",
    "40px",
    "12px",
    "40px",
    "12px",
    "12px",
    "12px",
    "40px",
  ];
  expect(layout.headers).toHaveLength(expectedWidths.length);
  layout.headers.forEach((header, index) => {
    expect(header.text).not.toContain("\n");
    expect(header.align).toBe(aligns[index]);
    expect(header.paddingLeft).toBe(headerPads[index]);
    expect(header.scrollWidth).toBeLessThanOrEqual(header.clientWidth);
    expect(Math.abs(header.width - expectedWidths[index])).toBeLessThanOrEqual(1);
  });
  expect(layout.cellAligns).toEqual([...aligns, ...aligns]);
  expect(layout.cellPaddingLefts).toEqual([...headerPads, ...headerPads]);
  expect(state.mutations).toHaveLength(0);
});

test("Loans remembers its own asset search", async ({ page }) => {
  const state = await fixture(page);
  state.total = 1;
  state.loans = [
    {
      accountId: "loans-binance",
      accountName: "Loans",
      accountType: "loans",
      identityId: bn,
      identityName: "main",
      platform: "binance",
      positionKey: "USDT/BTC",
      loanAssets: [{ assetSymbol: "USDT", amount: "16250" }],
      collateralAssets: [{ assetSymbol: "BTC", amount: "0.5" }],
      ltv: "0.5",
      marginCallLtv: null,
      liquidationLtv: null,
      freshness: "fresh",
      reportObservedAt: "2026-12-09T02:36:13Z",
      issues: [],
    },
  ];
  await page.goto(`/p/${portfolioId}/holdings/loans?symbol=btc`);
  await expect(page.getByRole("button", { name: "Filter loan asset: btc" })).toBeVisible();
  await page.getByRole("link", { name: "Futures", exact: true }).click();
  await expect(page).toHaveURL(`/p/${portfolioId}/holdings/futures`);
  await page.getByRole("link", { name: "Loans", exact: true }).click();
  await expect(page).toHaveURL(`/p/${portfolioId}/holdings/loans?symbol=btc`);
  await page.reload();
  await expect(page.getByRole("button", { name: "Filter loan asset: btc" })).toBeVisible();
});

async function fixture(page: Page) {
  const state = {
    requests: [] as URL[],
    mutations: [] as string[],
    failCandidates: false,
    failRows: false,
    noPoint: false,
    cycleId: portfolioId,
    total: 0,
    identityScope: "active" as "active" | "none" | "archived",
    searchResponse: null as Promise<void> | null,
    balances: [] as BalanceRow[],
    balanceIssues: [] as Issue[],
    earns: [] as EarnPositionRow[],
    duals: [] as DualPositionRow[],
    loans: [] as LoanPositionRow[],
  };
  await mockApi(
    page,
    sessionFixture({
      user: { username: "filters" },
      portfolio: { id: portfolioId, name: "Filters", timezone: "Asia/Shanghai" },
    }),
    async (route) => {
      const url = new URL(route.request().url());
      const path = url.pathname;
      if (route.request().method() !== "GET") state.mutations.push(path);
      if (path === "/api/v1/platforms")
        return route.fulfill({
          json: {
            items: [
              { id: "binance", name: "Binance", accountStructures: [] },
              { id: "okx", name: "OKX", accountStructures: [] },
              { id: "kraken", name: "Kraken", accountStructures: [] },
            ],
          },
        });
      if (path.endsWith("/identities")) {
        if (state.failCandidates)
          return route.fulfill({ status: 503, json: { detail: "Candidates unavailable" } });
        const identity = (
          id: string,
          platform: string,
          displayName: string,
          status = "enabled",
        ) => ({
          id,
          platform,
          displayName,
          status,
          accounts: [],
          connection: { status: "disabled" },
        });
        return route.fulfill({
          json: {
            items: [
              identity(bn, "binance", "main"),
              ...Array.from({ length: 24 }, (_, i) =>
                identity(`sub-${i}`, "binance", `sub-${String(i).padStart(2, "0")}`),
              ),
              identity(ok, "okx", "main"),
              identity(archived, "kraken", "old", "archived"),
            ]
              .filter(() => state.identityScope !== "none")
              .map((item) =>
                state.identityScope === "archived" ? { ...item, status: "archived" } : item,
              ),
          },
        });
      }
      if (/\/(balances|positions|earn-positions|dual-positions|loans)$/.test(path)) {
        state.requests.push(url);
        if (url.searchParams.get("q")) await state.searchResponse;
        if (state.failRows)
          return route.fulfill({ status: 503, json: { detail: "Rows unavailable" } });
        return route.fulfill({
          json: {
            context: {
              portfolioId,
              cycleId: state.noPoint ? null : (url.searchParams.get("cycleId") ?? state.cycleId),
              evaluatedAt: "2026-10-03T00:00:00Z",
              timezone: "Asia/Shanghai",
            },
            items: path.endsWith("/balances")
              ? state.balances
              : path.endsWith("/earn-positions")
                ? state.earns
                : path.endsWith("/dual-positions")
                  ? state.duals
                  : path.endsWith("/loans")
                    ? state.loans
                    : [],
            page: {
              offset: Number(url.searchParams.get("offset") ?? 0),
              limit: 50,
              total: state.total,
            },
            filteredTotalCompleteness: "complete",
            filteredTotalFreshness: "fresh",
            filteredTotalIssues: [],
            filteredPlatforms: [...new Set(state.loans.map((row) => row.platform))],
            manualOverlay: null,
            coverage: { complete: true, missingAccountIds: [] },
            filteredTotalUsd: "0",
            valuationCompleteness: "complete",
            issues: path.endsWith("/balances") ? state.balanceIssues : [],
          },
        });
      }
      if (path.endsWith("/manual-balances")) {
        const identityId = path.split("/").at(-2)!;
        return route.fulfill({
          json: {
            identityId,
            accountId: `manual-${identityId}`,
            version: 1,
            appliedVersion: null,
            items: [],
            appliedItems: [],
            pending: false,
          } satisfies ManualBalanceState,
        });
      }
      return route.fallback();
    },
  );
  return state;
}

test("Reload preserves mobile holdings filters and pagination without collection", async ({
  page,
}) => {
  const state = await fixture(page);
  await page.setViewportSize({ width: 390, height: 844 });
  const path = `/p/${portfolioId}/holdings/balances?platform=binance&identityId=${bn}&symbol=btc&offset=50`;
  await page.goto(path);
  await expect(page.getByRole("button", { name: "Filter asset: btc" })).toBeVisible();
  await expect.poll(() => state.requests.length).toBeGreaterThan(0);
  state.requests.length = 0;
  await page.reload();
  await expect(page).toHaveURL(path);
  await expect
    .poll(() =>
      state.requests.some(
        (url) =>
          url.searchParams.get("platform") === "binance" &&
          url.searchParams.get("identityId") === bn &&
          url.searchParams.get("q") === "btc" &&
          url.searchParams.get("offset") === "50",
      ),
    )
    .toBe(true);
  expect(state.mutations).toHaveLength(0);
});

test("Balance asset search keeps symbol queries and Observed discloses the correct stale reason", async ({
  page,
}) => {
  const state = await fixture(page);
  state.balances = [
    {
      availableToWithdraw: null,
      availableToTrade: null,
      liability: null,
      interest: null,
      unrealizedPnl: null,
      accountId: "funding",
      accountName: "Funding",
      accountType: "funding",
      identityId: bn,
      identityName: "main",
      platform: "binance",
      assetId: "asset",
      assetSymbol: "XBT",
      canonicalAssetSymbol: "BTC",
      equity: "1",
      priceUsd: "50000",
      equityUsd: "50000",
      noPrice: false,
      freshness: "stale",
      reportObservedAt: "2026-10-02T00:00:00Z",
    },
  ];
  state.balanceIssues = [
    { code: "stale", accountId: "other", detail: "A different account failed." },
    { code: "stale", accountId: "funding", detail: "Funding rate limited; previous report used." },
  ];
  await page.goto(`/p/${portfolioId}/holdings/balances`);
  await expect(page.getByRole("columnheader")).toHaveText([
    /Platform/,
    /Identity/,
    "Account",
    "Asset",
    "Equity",
    "Cash",
    "Price (USD)",
    "Equity (USD)",
    "Liability",
    "Unrealized PnL",
    "Risk exposure",
    "Issues",
  ]);
  await expect(page.getByRole("cell", { name: "XBT canonical asset: BTC" })).toBeVisible();
  await expect(page.getByRole("cell", { name: "Stale" })).toBeVisible();
  const stale = page.getByRole("button", { name: "Stale report for XBT" });
  await stale.focus();
  await expect(page.getByRole("tooltip")).toContainText(
    "Funding rate limited; previous report used.",
  );
  await page.keyboard.press("Escape");
  await expect(page.getByRole("tooltip")).toBeHidden();
  await page.getByRole("button", { name: "Search asset" }).click();
  await page.getByRole("textbox", { name: "Search asset" }).fill("btc");
  await expect
    .poll(() => state.requests.some((url) => url.searchParams.get("q") === "btc"))
    .toBe(true);
  await page.getByRole("button", { name: "Clear asset filter" }).click();
  await expect(page).not.toHaveURL(/symbol=/);

  state.balanceIssues = [];
  await page.reload();
  await stale.click();
  await expect(page.getByRole("tooltip")).toContainText(
    "An earlier successful account report is carried forward.",
  );
  expect(state.mutations).toHaveLength(0);
});

test("Risk exposure discloses a contract-only row and its mark price", async ({ page }) => {
  const state = await fixture(page);
  state.balances = [
    {
      accountId: "margin",
      accountName: "Portfolio margin",
      accountType: "portfolio_margin",
      identityId: bn,
      identityName: "main",
      platform: "binance",
      assetId: "asset-margin",
      assetSymbol: "BTC",
      canonicalAssetSymbol: "BTC",
      equity: "0",
      availableToWithdraw: null,
      availableToTrade: null,
      liability: "0",
      interest: null,
      unrealizedPnl: "0",
      priceUsd: "50000",
      equityUsd: "0",
      noPrice: true,
      riskExposure: "-0.5",
      contractOnly: true,
      priceSource: "contract",
      priceSourceSymbol: "BTCUSDT",
      freshness: "fresh",
      reportObservedAt: "2026-10-03T00:00:00Z",
    },
  ];
  state.balanceIssues = [];
  await page.goto(`/p/${portfolioId}/holdings/balances`);
  await expect(page.getByRole("columnheader")).toHaveText([
    /Platform/,
    /Identity/,
    "Account",
    "Asset",
    "Equity",
    "Cash",
    "Price (USD)",
    "Equity (USD)",
    "Liability",
    "Unrealized PnL",
    "Risk exposure",
    "Issues",
  ]);
  const contractOnly = page.getByRole("button", { name: "BTC", exact: true });
  await contractOnly.hover();
  await expect(page.getByRole("tooltip")).toHaveText("Contract only");
  await page.keyboard.press("Escape");
  await expect(page.getByText("Contract only", { exact: true })).toHaveCount(0);
  await contractOnly.focus();
  await expect(page.getByRole("tooltip")).toHaveText("Contract only");
  await page.keyboard.press("Escape");
  const exposure = page.getByRole("button", { name: "BTC risk exposure -0.5" });
  await exposure.hover();
  await expect(page.getByRole("tooltip")).toContainText("-$25,000");
  await expect(page.getByRole("tooltip")).toContainText("at contract mark price");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("tooltip")).toBeHidden();
  await exposure.focus();
  await expect(page.getByRole("tooltip")).toContainText("-$25,000");
  await page.keyboard.press("Escape");
  const header = page.getByRole("button", { name: "Risk exposure definition" });
  await header.focus();
  await expect(page.getByRole("tooltip")).toContainText("Spot equity plus");
  await expect(page.getByRole("tooltip")).toContainText(
    "Hover, focus, or tap a value for its USD value",
  );
  await page.keyboard.press("Escape");
  const price = page.getByRole("button", { name: "BTC contract mark price source" });
  await price.focus();
  await expect(page.getByRole("tooltip")).toContainText("BTCUSDT");
  await expect(page.getByRole("tooltip")).toContainText("not used for valuation");
  expect(state.mutations).toHaveLength(0);
});

test("Risk exposure discloses the signed USD value for spot prices", async ({ page }) => {
  const state = await fixture(page);
  const row = (
    values: Partial<BalanceRow> & Pick<BalanceRow, "accountId" | "assetId" | "assetSymbol">,
  ): BalanceRow => {
    const { accountId, assetId, assetSymbol, ...rest } = values;
    return {
      accountId,
      accountName: "Portfolio margin",
      accountType: "portfolio_margin",
      identityId: bn,
      identityName: "main",
      platform: "binance",
      assetId,
      assetSymbol,
      canonicalAssetSymbol: assetSymbol,
      equity: "0",
      availableToWithdraw: null,
      availableToTrade: null,
      liability: "0",
      interest: null,
      unrealizedPnl: "0",
      priceUsd: "1",
      equityUsd: "0",
      noPrice: false,
      riskExposure: "0",
      contractOnly: false,
      priceSource: "spot",
      priceSourceSymbol: null,
      freshness: "fresh",
      reportObservedAt: "2026-10-03T00:00:00Z",
      ...rest,
    };
  };
  state.balances = [
    row({
      accountId: "margin",
      assetId: "asset-ada",
      assetSymbol: "ADA",
      equity: "27785.66",
      priceUsd: "0.1458",
      equityUsd: "4051.15",
      liability: "2.71148",
      unrealizedPnl: "6090.24",
      riskExposure: "107.088",
    }),
    row({
      accountId: "margin",
      assetId: "asset-eth",
      assetSymbol: "ETH",
      priceUsd: "1721.57",
      riskExposure: "-5.198",
      contractOnly: true,
    }),
    row({
      accountId: "margin",
      assetId: "asset-uni",
      assetSymbol: "UNI",
      equity: "765",
      priceUsd: "4.753",
      equityUsd: "3636.05",
      riskExposure: "0",
    }),
    row({
      accountId: "margin",
      assetId: "asset-ltc",
      assetSymbol: "LTC",
      equity: "382.59",
      priceUsd: "40.61",
      equityUsd: "15536.99",
      riskExposure: "9.43609",
    }),
    row({
      accountId: "margin",
      assetId: "asset-xrp",
      assetSymbol: "XRP",
      equity: "11418.37",
      priceUsd: null,
      equityUsd: null,
      noPrice: true,
      riskExposure: "-0.5",
    }),
  ];
  state.balanceIssues = [];
  await page.goto(`/p/${portfolioId}/holdings/balances`);
  await expect(page.getByRole("columnheader")).toHaveText([
    /Platform/,
    /Identity/,
    "Account",
    "Asset",
    "Equity",
    "Cash",
    "Price (USD)",
    "Equity (USD)",
    "Liability",
    "Unrealized PnL",
    "Risk exposure",
    "Issues",
  ]);

  for (const [name, expected] of [
    ["ADA risk exposure 107.088", "$15.61"],
    ["ETH risk exposure -5.198", "-$8,948.72"],
    ["UNI risk exposure 0", "$0"],
    ["LTC risk exposure 9.43609", "$383.2"],
    ["XRP risk exposure -0.5", "USD value unavailable: price is missing."],
  ] as const) {
    await page.getByRole("button", { name }).focus();
    await expect(page.getByRole("tooltip")).toHaveText(expected);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("tooltip")).toBeHidden();
  }

  const ada = page.getByRole("button", { name: "ADA risk exposure 107.088" });
  await ada.hover();
  await expect(page.getByRole("tooltip")).toHaveText("$15.61");
  await page.keyboard.press("Escape");
  await ada.click();
  await expect(page.getByRole("tooltip")).toHaveText("$15.61");
  await ada.click();
  await expect(page.getByRole("tooltip")).toBeHidden();

  const header = page.getByRole("button", { name: "Risk exposure definition" });
  await header.focus();
  await expect(page.getByRole("tooltip")).toContainText(
    "Hover, focus, or tap a value for its USD value",
  );
  await page.keyboard.press("Escape");
  expect(state.mutations).toHaveLength(0);
});

test("Column filters link configured candidates with cascading dependency", async ({ page }) => {
  await fixture(page);
  await page.goto(`/p/${portfolioId}/holdings/futures`);
  const platform = page.getByRole("button", { name: "Filter platform: All", exact: true });
  await expect(page.getByRole("button", { name: "Filter identity: All" })).toHaveCount(0);
  await expect(page.getByRole("columnheader").filter({ hasText: "Identity" })).toBeVisible();
  await platform.click();
  await expect(page.getByRole("option")).toHaveText(["All", "Binance", "OKX"]);
  await page.getByRole("option", { name: "Binance", exact: true }).click();
  await expect(page).toHaveURL(/platform=binance/);
  const identity = page.getByRole("button", { name: "Filter identity: All", exact: true });
  await expect(identity).toBeVisible();
  await identity.click();
  await page.getByRole("option", { name: "main", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`platform=binance&identityId=${bn}`));
  const platformActive = page.getByRole("button", { name: "Filter platform: Binance" });
  await platformActive.click();
  await page.getByRole("button", { name: "Clear platform filter" }).click();
  await expect(page).not.toHaveURL(/platform=/);
  await expect(page).not.toHaveURL(/identityId=/);
  await expect(page.getByRole("button", { name: "Filter identity: All" })).toHaveCount(0);
  await platform.focus();
  await page.keyboard.press("ArrowDown");
  await expect(page.getByRole("option")).toHaveText(["All", "Binance", "OKX"]);
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await expect(identity).toBeVisible();
  await identity.click();
  await expect(page.getByRole("option")).toHaveText(["All", "main"]);
  await page.keyboard.press("Escape");
  await expect(identity).toBeFocused();
  await page.getByRole("button", { name: "Clear filters", exact: true }).click();
  await expect(page).toHaveURL(`/p/${portfolioId}/holdings/futures`);
  await expect(page.locator("select")).toHaveCount(0);
  await expect(page.getByRole("button", { name: /^Filter Account/ })).toHaveCount(0);
});

test("Search debounces, respects composition, and keeps its input through loading", async ({
  page,
}) => {
  const state = await fixture(page);
  let releaseResponse!: () => void;
  state.searchResponse = new Promise<void>((resolve) => {
    releaseResponse = resolve;
  });
  const searches = () => state.requests.flatMap((url) => url.searchParams.get("q") ?? []);
  try {
    await page.goto(`/p/${portfolioId}/holdings/futures?offset=50`);
    await page.getByRole("button", { name: "Search symbol" }).click();
    const input = page.getByRole("textbox", { name: "Search symbol" });
    await page.clock.install({ time: new Date("2026-10-08T00:00:00Z") });
    await page.clock.pauseAt(new Date("2026-10-08T00:00:01Z"));
    await input.fill("b");
    await page.clock.runFor(200);
    await input.fill("btc");
    await page.clock.runFor(249);
    expect(searches()).toEqual([]);
    await page.clock.runFor(1);
    await expect.poll(searches).toEqual(["btc"]);
    await expect(page.getByRole("cell", { name: "Loading positions." })).toBeVisible();
    await expect(input).toBeFocused();
    await expect(page).not.toHaveURL(/offset=/);
    releaseResponse();
    await expect
      .poll(async () => {
        // Deliver query notifications as the released response reaches the browser.
        await page.clock.runFor(1);
        return page.getByRole("cell", { name: "Loading positions." }).isVisible();
      })
      .toBe(false);

    await input.dispatchEvent("compositionstart");
    await input.fill("牛来");
    await page.clock.runFor(1000);
    expect(searches()).toEqual(["btc"]);
    await input.dispatchEvent("compositionend", { data: "牛来" });
    await page.clock.runFor(250);
    await expect.poll(searches).toEqual(["btc", "牛来"]);
    await input.press("Home");
    await expect(input).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("button", { name: "Filter symbol: 牛来" })).toBeFocused();
    await page.keyboard.press("Enter");
    await page.getByRole("button", { name: "Clear symbol filter" }).click();
    await expect(page).not.toHaveURL(/symbol=/);
  } finally {
    releaseResponse();
  }
});

test("Pending search stays with its own top-level tab and reset cancels it", async ({ page }) => {
  const state = await fixture(page);
  await page.goto(`/p/${portfolioId}/holdings/futures`);
  const tabs = page.getByRole("navigation", { name: "Holdings views" });
  await expect(tabs.getByRole("link")).toHaveText([
    "Balances",
    "Futures",
    "Earn",
    "Dual investment",
    "Loans",
  ]);
  await expect(page.getByRole("tablist")).toHaveCount(0);
  await page.getByRole("button", { name: "Search symbol" }).click();
  await page.clock.install({ time: new Date("2026-10-08T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-10-08T00:00:01Z"));
  await page.getByRole("textbox", { name: "Search symbol" }).fill("eth");
  await tabs.getByRole("link", { name: "Dual investment", exact: true }).click();
  await expect(page).toHaveURL(`/p/${portfolioId}/holdings/dual-investment`);
  await expect(page.getByRole("button", { name: "Search pair" })).toBeVisible();
  await page.getByRole("button", { name: "Search pair" }).click();
  await page.getByRole("textbox", { name: "Search pair" }).fill("btc");
  await page.getByRole("button", { name: "Clear filters", exact: true }).click();
  await page.clock.runFor(1000);
  expect(state.requests.some((url) => url.searchParams.get("q") === "btc")).toBe(false);
  await expect(page).not.toHaveURL(/symbol=/);
  await tabs.getByRole("link", { name: "Futures", exact: true }).click();
  await expect(page.getByRole("button", { name: "Filter symbol: eth" })).toBeVisible();
  await expect(page).toHaveURL(/futures\?symbol=eth$/);
  await tabs.getByRole("link", { name: "Balances", exact: true }).click();
  await expect(page.getByRole("button", { name: "Search asset" })).toBeVisible();
});

test("Each tab restores its filters and page; history and explicit URLs win", async ({ page }) => {
  await fixture(page);
  await page.goto(
    `/p/${portfolioId}/holdings/futures?platform=binance&identityId=${bn}&symbol=eth&offset=50`,
  );
  const tabs = page.getByRole("navigation", { name: "Holdings views" });
  await expect(page.getByRole("button", { name: "Filter symbol: eth" })).toBeVisible();
  await tabs.getByRole("link", { name: "Balances", exact: true }).click();
  await expect(page.getByRole("button", { name: "Filter platform: All" })).toBeVisible();
  await page.getByRole("button", { name: "Search asset" }).click();
  await page.getByRole("textbox", { name: "Search asset" }).fill("btc");
  await tabs.getByRole("link", { name: "Futures", exact: true }).click();
  await expect(page).toHaveURL(
    new RegExp(`futures\\?platform=binance&identityId=${bn}&symbol=eth&offset=50$`),
  );
  await page.goBack();
  await expect(page).toHaveURL(/balances\?symbol=btc$/);
  await page.goForward();
  await expect(page).toHaveURL(/offset=50$/);
  await tabs.getByRole("link", { name: "Balances", exact: true }).click();
  await expect(page).toHaveURL(/balances\?symbol=btc$/);
  await page.goto(`/p/${portfolioId}/holdings`);
  await expect(page).toHaveURL(`/p/${portfolioId}/holdings/balances`);
});

test("Unsupported parameters are excluded and invalid selections normalize after candidates load", async ({
  page,
}) => {
  const state = await fixture(page);
  await page.goto(
    `/p/${portfolioId}/holdings/balances?accountId=old&groupBy=asset&platform=okx&identityId=${bn}&offset=50`,
  );
  await expect(page).toHaveURL(
    (url) =>
      url.searchParams.get("platform") === "okx" &&
      !url.searchParams.has("identityId") &&
      !url.searchParams.has("offset"),
  );
  await expect(page.getByRole("columnheader").nth(1)).toContainText("Identity");
  await expect(page.getByRole("heading", { name: "Groups", exact: true })).toHaveCount(0);
  expect(
    state.requests.every(
      (url) =>
        !url.searchParams.has("accountId") &&
        !url.searchParams.has("groupBy") &&
        !url.searchParams.has("identityId"),
    ),
  ).toBe(true);
  await page.goto(`/p/${portfolioId}/holdings/futures?identityId=malformed`);
  await expect(page).toHaveURL(`/p/${portfolioId}/holdings/futures`);
  expect(state.requests.some((url) => url.searchParams.get("identityId") === "malformed")).toBe(
    false,
  );
});

test("Headers survive errors/no point and popovers fit narrow viewports", async ({ page }) => {
  const state = await fixture(page);
  state.noPoint = true;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/p/${portfolioId}/holdings/futures`);
  const platform = page.getByRole("button", { name: "Filter platform: All" });
  await platform.click();
  const choices = page.getByRole("listbox", { name: "Choose platform" });
  await expect(choices).toBeVisible();
  const bounds = await choices.boundingBox();
  expect(bounds!.x).toBeGreaterThanOrEqual(8);
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(382);
  expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(836);
  await choices.evaluate((element) => {
    element.scrollTop = 200;
  });
  await expect(choices).toBeVisible();
  await page
    .getByRole("table")
    .locator("..")
    .evaluate((element) => {
      element.scrollLeft += 100;
    });
  await expect(choices).toBeHidden();
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
  state.failRows = true;
  await page.getByRole("button", { name: "Search symbol" }).click();
  await page.getByRole("textbox", { name: "Search symbol" }).fill("no-match");
  await expect(page.getByRole("alert")).toContainText("Rows unavailable");
  await expect(page.getByRole("textbox", { name: "Search symbol" })).toBeFocused();
});

test("Candidate failure keeps URL conditions until a successful retry", async ({ page }) => {
  const state = await fixture(page);
  state.failCandidates = true;
  await page.goto(`/p/${portfolioId}/holdings/futures?platform=binance&identityId=${bn}`);
  await expect(page.getByRole("alert")).toContainText("Candidates unavailable");
  await expect(page).toHaveURL(new RegExp(`identityId=${bn}`));
  expect(state.requests).toHaveLength(0);
  state.failCandidates = false;
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await expect(page.getByRole("button", { name: "Filter identity: main" })).toBeEnabled();
  await expect.poll(() => state.requests.length).toBeGreaterThan(0);
});

for (const view of ["balances", "futures", "earn", "dual-investment"]) {
  for (const scope of ["none", "archived", "active"] as const) {
    test(`${view} guides ${scope} identities before the first point`, async ({ page }) => {
      const state = await fixture(page);
      state.noPoint = true;
      state.identityScope = scope;
      await page.goto(`/p/${portfolioId}/holdings/${view}`);
      if (scope === "active") {
        await expect(
          page.getByText("Run a collection cycle to create the first valuation point."),
        ).toBeVisible();
        await expect(
          page.getByRole("main").getByRole("link", { name: "Overview", exact: true }),
        ).toHaveAttribute("href", `/p/${portfolioId}/overview`);
      } else {
        await expect(
          page.getByText(scope === "none" ? "No identities yet" : "No active identities", {
            exact: true,
          }),
        ).toBeVisible();
        await expect(
          page.getByText("Add an identity to start tracking account values."),
        ).toBeVisible();
        await page.getByRole("link", { name: "Manage identities", exact: true }).click();
        await expect(page).toHaveURL(`/p/${portfolioId}/data/identities`);
      }
      expect(state.mutations).toHaveLength(0);
    });
  }

  test(`${view} does not infer setup state from a failed identity read`, async ({ page }) => {
    const state = await fixture(page);
    state.noPoint = true;
    state.failCandidates = true;
    await page.goto(`/p/${portfolioId}/holdings/${view}`);
    await expect(page.getByRole("alert")).toContainText("Candidates unavailable");
    await expect(
      page.getByText("Check the notice above to retry loading identities."),
    ).toBeVisible();
    await expect(page.getByRole("link", { name: "Manage identities" })).toHaveCount(0);
    await expect(
      page.getByText("Run a collection cycle to create the first valuation point."),
    ).toHaveCount(0);
    state.failCandidates = false;
    await page.getByRole("button", { name: "Retry", exact: true }).click();
    await expect(
      page.getByText("Run a collection cycle to create the first valuation point."),
    ).toBeVisible();
  });
}

test("Pagination pins the first valuation point until a browser reload", async ({ page }) => {
  const state = await fixture(page);
  state.total = 100;
  await page.goto(`/p/${portfolioId}/holdings/balances`);
  await expect(page.getByRole("button", { name: "Next", exact: true })).toBeEnabled();
  expect(state.requests).toHaveLength(1);
  expect(state.requests[0].searchParams.has("cycleId")).toBe(false);
  state.cycleId = "00000000-0000-7000-8000-000000000099";
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await expect.poll(() => state.requests.length).toBe(2);
  expect(state.requests[1].searchParams.get("cycleId")).toBe(portfolioId);
  expect(state.requests[1].searchParams.get("offset")).toBe("50");
  await page.reload();
  await expect.poll(() => state.requests.length).toBe(3);
  expect(state.requests[2].searchParams.has("cycleId")).toBe(false);
});
