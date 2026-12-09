import { mockApi } from "./support/api";
import { sessionFixture } from "./support/session";
import { expect, test, type Page } from "@playwright/test";
import type {
  PutRiskConfigRequest,
  RiskChannelTestResult,
  RiskConfig,
} from "../src/api/generated/types.gen";

const portfolioId = "00000000-0000-7000-8000-000000000001";
const path = "/api/v1/risk/config";
const channelTestPath = "/api/v1/risk/config/channels";

type Write = { version: string | undefined; body: PutRiskConfigRequest };
type TestRequest = { channel: string; chatId: string; token?: string };

function config(overrides: Partial<RiskConfig> = {}): RiskConfig {
  return {
    metrics: {
      realLeverage: { mediumThreshold: "2", highThreshold: "3" },
      maintenanceMarginRatio: { mediumThreshold: "0.025", highThreshold: "0.1" },
      liquidationDistance: { mediumThreshold: "0.5", highThreshold: "0.2" },
      loanLtv: { mediumThreshold: "0.7", highThreshold: "0.8" },
    },
    channels: {
      warning: { enabled: false, chatId: "", tokenConfigured: false, tokenSetAt: null },
      critical: { enabled: false, chatId: "", tokenConfigured: false, tokenSetAt: null },
    },
    version: 0,
    updatedAt: null,
    ...overrides,
  };
}

async function fixture(page: Page, initial: RiskConfig) {
  const state = {
    config: initial,
    writes: [] as Write[],
    tests: [] as TestRequest[],
    conflict: false,
    unavailable: false,
    testFailure: false,
  };
  await mockApi(
    page,
    sessionFixture({ portfolio: { id: portfolioId, name: "Risk check", timezone: "UTC" } }),
    async (route) => {
      const request = route.request();
      const url = new URL(request.url()).pathname;
      if (url === path) {
        if (request.method() === "GET") {
          return route.fulfill({ json: state.config });
        }
        if (request.method() === "PUT") {
          const body = request.postDataJSON() as PutRiskConfigRequest;
          state.writes.push({ version: request.headers()["if-edit-version"], body });
          if (state.conflict) {
            return route.fulfill({ status: 412, json: { detail: "Version conflict" } });
          }
          if (state.unavailable && (body.channels.warning.token || body.channels.critical.token)) {
            return route.fulfill({
              status: 503,
              json: {
                detail:
                  "The instance master key is required to store the bot token. Clear the token to save the other settings.",
              },
            });
          }
          const channel = (key: "warning" | "critical") => ({
            enabled: body.channels[key].enabled,
            chatId: body.channels[key].chatId,
            tokenConfigured:
              Boolean(body.channels[key].token) || state.config.channels[key].tokenConfigured,
            tokenSetAt: body.channels[key].token
              ? "2026-10-03T10:00:00Z"
              : state.config.channels[key].tokenSetAt,
          });
          state.config = {
            metrics: body.metrics,
            channels: { warning: channel("warning"), critical: channel("critical") },
            version: state.config.version + 1,
            updatedAt: "2026-10-03T10:00:00Z",
          };
          return route.fulfill({ json: state.config });
        }
      }
      if (url.startsWith(channelTestPath) && url.endsWith("/test") && request.method() === "POST") {
        const channel = url.split("/").at(-2) ?? "";
        state.tests.push({ channel, ...(request.postDataJSON() as Omit<TestRequest, "channel">) });
        if (state.testFailure) {
          return route.fulfill({ status: 422, json: { detail: "Bad Request: chat not found" } });
        }
        return route.fulfill({
          json: {
            messageId: 41,
            chatTitle: "Plutus alerts",
            botUsername: "plutus_bot",
            sentAt: "2026-10-03T10:15:00Z",
          } satisfies RiskChannelTestResult,
        });
      }
      return route.fallback();
    },
  );
  return state;
}

function channelRegion(page: Page, name: "Warning channel" | "Critical channel") {
  return page.getByRole("region", { name });
}

test("Risk config loads defaults, switches tabs, and saves the loaded version", async ({
  page,
}) => {
  const state = await fixture(
    page,
    config({
      version: 2,
      channels: {
        warning: {
          enabled: true,
          chatId: "@plutus_warn",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        },
        critical: {
          enabled: false,
          chatId: "-1009876543210",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        },
      },
    }),
  );
  await page.goto(`/p/${portfolioId}/risk/config`);

  await expect(page.getByRole("heading", { name: "Risk", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Config", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(page.getByRole("tab", { name: "Thresholds" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(page.getByLabel("Real leverage medium threshold")).toHaveValue("2");
  await expect(page.getByLabel("Real leverage high threshold")).toHaveValue("3");
  await expect(page.getByLabel("Maintenance margin ratio medium threshold")).toHaveValue("0.025");
  await expect(page.getByLabel("Maintenance margin ratio high threshold")).toHaveValue("0.1");
  await expect(page.getByLabel("Liquidation distance medium threshold")).toHaveValue("0.5");
  await expect(page.getByLabel("Liquidation distance high threshold")).toHaveValue("0.2");
  await expect(page.getByLabel("Loan LTV medium threshold")).toHaveValue("0.7");
  await expect(page.getByLabel("Loan LTV high threshold")).toHaveValue("0.8");
  await expect(page.getByText("At or below", { exact: true })).toBeVisible();

  await page.getByLabel("Real leverage high threshold").fill("3.5");
  await page.getByRole("tab", { name: "Alert channels" }).click();
  await expect(channelRegion(page, "Warning channel")).toBeVisible();
  await expect(channelRegion(page, "Critical channel")).toBeVisible();
  await expect(page.getByText("Configured")).toHaveCount(2);

  await channelRegion(page, "Critical channel").getByLabel("Chat ID").fill("-1001234567890");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect.poll(() => state.writes.length).toBe(1);
  expect(state.writes[0]?.version).toBe("2");
  expect(state.writes[0]?.body.metrics.realLeverage.mediumThreshold).toBe("2");
  expect(state.writes[0]?.body.metrics.realLeverage.highThreshold).toBe("3.5");
  expect(state.writes[0]?.body.metrics.maintenanceMarginRatio.mediumThreshold).toBe("0.025");
  expect(state.writes[0]?.body.metrics.liquidationDistance.mediumThreshold).toBe("0.5");
  expect(state.writes[0]?.body.metrics.liquidationDistance.highThreshold).toBe("0.2");
  expect(state.writes[0]?.body.metrics.loanLtv.mediumThreshold).toBe("0.7");
  expect(state.writes[0]?.body.metrics.loanLtv.highThreshold).toBe("0.8");
  expect(state.writes[0]?.body.channels.warning).not.toHaveProperty("token");
  expect(state.writes[0]?.body.channels.critical.chatId).toBe("-1001234567890");
  expect(state.writes[0]?.body.channels.critical).not.toHaveProperty("token");
  await expect(page.getByText("Saved just now")).toBeVisible();
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeEnabled();

  const critical = channelRegion(page, "Critical channel");
  await critical.getByRole("button", { name: "Replace" }).click();
  await critical
    .getByLabel("Critical channel bot token", { exact: true })
    .fill("123456:stored-secret");
  await critical.getByRole("button", { name: "Use token" }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect.poll(() => state.writes.length).toBe(2);
  expect(state.writes[1]?.version).toBe("3");
  expect(state.writes[1]?.body.channels.critical.token).toBe("123456:stored-secret");
  await expect(page.getByText("Configured")).toHaveCount(2);
});

test("Validation blocks a bad order and an enabled channel without delivery settings", async ({
  page,
}) => {
  const state = await fixture(page, config());
  await page.goto(`/p/${portfolioId}/risk/config`);

  await page.getByLabel("Real leverage medium threshold").fill("3");
  await page.getByLabel("Real leverage high threshold").fill("3");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(page.getByText("Must be below the high threshold.")).toBeVisible();
  await expect(page.getByLabel("Real leverage medium threshold")).toBeFocused();
  expect(state.writes).toHaveLength(0);

  // Liquidation distance is the inverted pair: its medium threshold must be
  // above the high threshold.
  await page.getByLabel("Real leverage high threshold").fill("4");
  await page.getByLabel("Liquidation distance medium threshold").fill("0.2");
  await page.getByLabel("Liquidation distance high threshold").fill("0.5");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("Must be above the high threshold.")).toBeVisible();
  await expect(page.getByLabel("Liquidation distance medium threshold")).toBeFocused();
  expect(state.writes).toHaveLength(0);

  // Fix both pairs before the channel fields can be submitted.
  await page.getByLabel("Liquidation distance medium threshold").fill("0.5");
  await page.getByLabel("Liquidation distance high threshold").fill("0.2");
  await page.getByRole("tab", { name: "Alert channels" }).click();
  await channelRegion(page, "Warning channel")
    .getByText("Send MEDIUM risk alerts to Telegram")
    .click();
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(page.getByText("Enter a chat ID for this channel.")).toBeVisible();
  await expect(page.getByText("Enter a bot token for this channel.")).toBeVisible();
  expect(state.writes).toHaveLength(0);
});

test("Each channel tests its stored token and a typed replacement", async ({ page }) => {
  const state = await fixture(
    page,
    config({
      version: 1,
      channels: {
        warning: {
          enabled: true,
          chatId: "@plutus_warn",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        },
        critical: {
          enabled: true,
          chatId: "@plutus_critical",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        },
      },
    }),
  );
  await page.goto(`/p/${portfolioId}/risk/config?tab=channels`);

  const warning = channelRegion(page, "Warning channel");
  await warning.getByRole("button", { name: "Send test message" }).click();
  await expect.poll(() => state.tests.length).toBe(1);
  expect(state.tests[0]).toEqual({ channel: "warning", chatId: "@plutus_warn" });
  await expect(warning.getByText(/Delivered to "Plutus alerts"/)).toBeVisible();
  await expect(warning.getByText(/message 41/)).toBeVisible();

  await warning.getByRole("button", { name: "Replace" }).click();
  await warning.getByLabel("Warning channel bot token", { exact: true }).fill("123456:cancel-me");
  await warning.getByRole("button", { name: "Cancel" }).click();
  await expect(warning.getByText("Configured")).toBeVisible();

  await warning.getByRole("button", { name: "Replace" }).click();
  await warning.getByLabel("Warning channel bot token", { exact: true }).fill("123456:new-secret");
  await warning.getByRole("button", { name: "Use token" }).click();
  await warning.getByRole("button", { name: "Send test message" }).click();
  await expect.poll(() => state.tests.length).toBe(2);
  expect(state.tests[1]).toEqual({
    channel: "warning",
    chatId: "@plutus_warn",
    token: "123456:new-secret",
  });

  state.testFailure = true;
  await channelRegion(page, "Critical channel")
    .getByRole("button", { name: "Send test message" })
    .click();
  await expect(page.getByText("The test message was rejected.")).toBeVisible();
  await expect(page.getByText("Bad Request: chat not found")).toBeVisible();
});

test("A version conflict keeps the form and reloads the latest values", async ({ page }) => {
  const state = await fixture(page, config({ version: 3 }));
  await page.goto(`/p/${portfolioId}/risk/config`);

  await page.getByLabel("Real leverage high threshold").fill("4");
  state.conflict = true;
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(
    page.getByText("These settings changed elsewhere. Reload the latest values before saving."),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeDisabled();
  await expect(page.getByLabel("Real leverage high threshold")).toHaveValue("4");

  state.conflict = false;
  await page.getByRole("button", { name: "Reload" }).click();
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeEnabled();
  await expect(page.getByLabel("Real leverage high threshold")).toHaveValue("3");
});

test("A save with a token without the master key focuses the token field", async ({ page }) => {
  const state = await fixture(page, config({ version: 1 }));
  state.unavailable = true;
  await page.goto(`/p/${portfolioId}/risk/config?tab=channels`);

  const critical = channelRegion(page, "Critical channel");
  await critical.getByText("Send HIGH risk alerts to Telegram").click();
  await critical.getByLabel("Chat ID").fill("@plutus_critical");
  await critical
    .getByLabel("Critical channel bot token", { exact: true })
    .fill("123456:new-secret");
  await page.getByRole("tab", { name: "Thresholds" }).click();
  await page.getByLabel("Real leverage high threshold").fill("3.5");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(
    page.getByText(/The instance master key is required to store the bot token/),
  ).toBeVisible();
  await expect(page.getByRole("tab", { name: "Alert channels" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(critical.getByLabel("Critical channel bot token", { exact: true })).toBeFocused();
});

test("A save focuses the first invalid field on the other tab", async ({ page }) => {
  const state = await fixture(page, config());
  await page.goto(`/p/${portfolioId}/risk/config?tab=channels`);

  const warning = channelRegion(page, "Warning channel");
  await warning.getByText("Send MEDIUM risk alerts to Telegram").click();
  await page.getByRole("tab", { name: "Thresholds" }).click();
  await page.getByLabel("Real leverage high threshold").fill("3.5");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(page.getByRole("tab", { name: "Alert channels" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(warning.getByLabel("Warning channel bot token", { exact: true })).toBeFocused();
  expect(state.writes).toHaveLength(0);
});

test("Risk config stays contained at 375px dark", async ({ page }) => {
  await fixture(
    page,
    config({
      version: 1,
      channels: {
        warning: {
          enabled: true,
          chatId: "@plutus_warn",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        },
        critical: {
          enabled: true,
          chatId: "@plutus_critical",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        },
      },
    }),
  );
  await page.setViewportSize({ width: 375, height: 812 });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto(`/p/${portfolioId}/risk/config`);

  await expect(page.getByRole("heading", { name: "Risk", exact: true })).toBeVisible();
  await expect(page.getByLabel("Real leverage medium threshold")).toBeVisible();
  await expect
    .poll(() => page.evaluate(() => document.documentElement.dataset.resolvedTheme))
    .toBe("dark");
  const overflow = () =>
    page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
  expect(await overflow()).toBeLessThanOrEqual(0);

  await page.getByRole("tab", { name: "Alert channels" }).click();
  await expect(page.getByRole("button", { name: "Send test message" }).first()).toBeVisible();
  expect(await overflow()).toBeLessThanOrEqual(0);
});
