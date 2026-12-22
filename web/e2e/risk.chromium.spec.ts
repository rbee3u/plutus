import { mockApi } from "./support/api";
import { sessionFixture } from "./support/session";
import { expect, test, type Page } from "@playwright/test";
import type {
  PutRiskChannelSettingsRequest,
  PutRiskThresholdsRequest,
  RiskChannelConfig,
  RiskChannelSettings,
  RiskChannelTestResult,
  RiskThresholds,
} from "../src/api/generated/types.gen";

const portfolioId = "00000000-0000-7000-8000-000000000001";
const thresholdsPath = `/api/v1/portfolios/${portfolioId}/risk/thresholds`;
const channelsPath = "/api/v1/risk/channels";
const channelTestPath = "/api/v1/risk/channels";

type ThresholdWrite = { version: string | undefined; body: PutRiskThresholdsRequest };
type ChannelWrite = { version: string | undefined; body: PutRiskChannelSettingsRequest };
type TestRequest = { channel: string; chatId: string; token?: string };

function thresholds(overrides: Partial<RiskThresholds> = {}): RiskThresholds {
  return {
    metrics: {
      realLeverage: { mediumThreshold: "2", highThreshold: "3" },
      maintenanceMarginRatio: { mediumThreshold: "0.025", highThreshold: "0.1" },
      liquidationDistance: { mediumThreshold: "0.5", highThreshold: "0.2" },
      loanLtv: { mediumThreshold: "0.7", highThreshold: "0.8" },
    },
    version: 0,
    updatedAt: null,
    ...overrides,
  };
}

function channelConfig(overrides: Partial<RiskChannelConfig> = {}): RiskChannelConfig {
  return {
    enabled: false,
    chatId: "",
    tokenConfigured: false,
    tokenSetAt: null,
    ...overrides,
  };
}

function channels(overrides: Partial<RiskChannelSettings> = {}): RiskChannelSettings {
  return {
    channels: {
      warning: channelConfig(),
      critical: channelConfig(),
    },
    version: 0,
    updatedAt: null,
    ...overrides,
  };
}

async function fixture(
  page: Page,
  initial: { thresholds?: RiskThresholds; channels?: RiskChannelSettings } = {},
) {
  const state = {
    thresholds: initial.thresholds ?? thresholds(),
    channels: initial.channels ?? channels(),
    thresholdWrites: [] as ThresholdWrite[],
    channelWrites: [] as ChannelWrite[],
    tests: [] as TestRequest[],
    thresholdsConflict: false,
    channelsConflict: false,
    unavailable: false,
    testFailure: false,
  };
  await mockApi(
    page,
    sessionFixture({ portfolio: { id: portfolioId, name: "Risk check", timezone: "UTC" } }),
    async (route) => {
      const request = route.request();
      const url = new URL(request.url()).pathname;
      if (url === thresholdsPath) {
        if (request.method() === "GET") {
          return route.fulfill({ json: state.thresholds });
        }
        if (request.method() === "PUT") {
          const body = request.postDataJSON() as PutRiskThresholdsRequest;
          state.thresholdWrites.push({ version: request.headers()["if-edit-version"], body });
          if (state.thresholdsConflict) {
            return route.fulfill({ status: 412, json: { detail: "Version conflict" } });
          }
          state.thresholds = {
            metrics: body.metrics,
            version: state.thresholds.version + 1,
            updatedAt: "2026-10-03T10:00:00Z",
          };
          return route.fulfill({ json: state.thresholds });
        }
      }
      if (url === channelsPath) {
        if (request.method() === "GET") {
          return route.fulfill({ json: state.channels });
        }
        if (request.method() === "PUT") {
          const body = request.postDataJSON() as PutRiskChannelSettingsRequest;
          state.channelWrites.push({ version: request.headers()["if-edit-version"], body });
          if (state.channelsConflict) {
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
              Boolean(body.channels[key].token) || state.channels.channels[key].tokenConfigured,
            tokenSetAt: body.channels[key].token
              ? "2026-10-03T10:00:00Z"
              : state.channels.channels[key].tokenSetAt,
          });
          state.channels = {
            channels: { warning: channel("warning"), critical: channel("critical") },
            version: state.channels.version + 1,
            updatedAt: "2026-10-03T10:00:00Z",
          };
          return route.fulfill({ json: state.channels });
        }
      }
      if (
        url.startsWith(`${channelTestPath}/`) &&
        url.endsWith("/test") &&
        request.method() === "POST"
      ) {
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

test("Risk config loads and saves thresholds and channels independently", async ({ page }) => {
  const state = await fixture(page, {
    thresholds: thresholds({ version: 2 }),
    channels: channels({
      version: 3,
      channels: {
        warning: channelConfig({
          enabled: true,
          chatId: "@plutus_warn",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        }),
        critical: channelConfig({
          enabled: false,
          chatId: "-1009876543210",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        }),
      },
    }),
  });
  await page.goto(`/p/${portfolioId}/risk/config`);

  await expect(page.getByRole("heading", { name: "Risk", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Config", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
  const thresholdsTab = page.getByRole("tab", { name: /Portfolio thresholds/ });
  await expect(thresholdsTab).toHaveAttribute("aria-selected", "true");
  await page.getByRole("button", { name: "About portfolio thresholds" }).click();
  await expect(page.getByRole("tooltip")).toContainText(
    "Thresholds are per portfolio. These thresholds apply only to Risk check. Changes apply on next Overview read or alert.",
  );
  await page.keyboard.press("Escape");
  await expect(page.getByLabel("Real leverage medium threshold")).toHaveValue("2");
  await expect(page.getByLabel("Real leverage high threshold")).toHaveValue("3");
  await expect(page.getByLabel("Maintenance margin ratio medium threshold")).toHaveValue("2.5");
  await expect(page.getByLabel("Maintenance margin ratio high threshold")).toHaveValue("10");
  await expect(page.getByLabel("Liquidation distance medium threshold")).toHaveValue("50");
  await expect(page.getByLabel("Liquidation distance high threshold")).toHaveValue("20");
  await expect(page.getByLabel("Loan LTV medium threshold")).toHaveValue("70");
  await expect(page.getByLabel("Loan LTV high threshold")).toHaveValue("80");
  await expect(page.getByText("at or below", { exact: true })).toBeVisible();
  await expect(
    page.getByText("No metric reaches a threshold. No alert.", { exact: true }),
  ).toBeVisible();
  await expect(page.getByText(/Sends a WARNING to the warning channel\./)).toBeVisible();
  await expect(page.getByText(/Sends a CRITICAL to the critical channel\./)).toBeVisible();
  await expect(page.getByText("What is rated", { exact: true })).toHaveCount(0);
  await expect(
    page.getByText("Negative adjusted equity is HIGH immediately.", { exact: false }),
  ).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Save thresholds", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Save channels", exact: true })).toHaveCount(0);

  await page.getByLabel("Real leverage high threshold").fill("3.5");
  await page.getByRole("tab", { name: /User alert channels/ }).click();
  await page.getByRole("button", { name: "About user alert channels" }).click();
  await expect(page.getByRole("tooltip")).toContainText(
    "Alert channels are per user. These alert channels apply to every portfolio you own. Changes apply on next Overview read or alert.",
  );
  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "Save channels", exact: true })).toBeVisible();
  await expect(thresholdsTab).toHaveAttribute(
    "aria-label",
    "Portfolio thresholds, unsaved changes",
  );

  await thresholdsTab.click();
  await expect(page.getByLabel("Real leverage high threshold")).toHaveValue("3.5");
  await page.getByRole("button", { name: "Save thresholds", exact: true }).click();
  await expect.poll(() => state.thresholdWrites.length).toBe(1);
  expect(state.thresholdWrites[0]?.version).toBe("2");
  expect(state.thresholdWrites[0]?.body.metrics.realLeverage.highThreshold).toBe("3.5");
  expect(state.thresholdWrites[0]?.body.metrics.maintenanceMarginRatio.mediumThreshold).toBe(
    "0.025",
  );
  expect(state.thresholdWrites[0]?.body.metrics.liquidationDistance.mediumThreshold).toBe("0.5");
  expect(state.thresholdWrites[0]?.body.metrics.loanLtv.highThreshold).toBe("0.8");
  await expect(
    page.getByRole("tabpanel", { name: "Portfolio thresholds" }).getByText("Saved just now"),
  ).toBeVisible();
  expect(state.channelWrites).toHaveLength(0);

  await page.getByRole("tab", { name: "User alert channels", exact: true }).click();
  await expect(channelRegion(page, "Warning channel")).toBeVisible();
  await expect(channelRegion(page, "Critical channel")).toBeVisible();
  await expect(page.getByText("Configured")).toHaveCount(2);

  await channelRegion(page, "Critical channel")
    .getByLabel("Chat ID", { exact: true })
    .fill("-1001234567890");
  await page.getByRole("button", { name: "Save channels", exact: true }).click();
  await expect.poll(() => state.channelWrites.length).toBe(1);
  expect(state.channelWrites[0]?.version).toBe("3");
  expect(state.channelWrites[0]?.body.channels.warning).not.toHaveProperty("token");
  expect(state.channelWrites[0]?.body.channels.critical.chatId).toBe("-1001234567890");
  expect(state.channelWrites[0]?.body.channels.critical).not.toHaveProperty("token");
  await expect(
    page.getByRole("tabpanel", { name: "User alert channels" }).getByText("Saved just now"),
  ).toBeVisible();
  expect(state.thresholdWrites).toHaveLength(1);

  await page.getByRole("tab", { name: /Portfolio thresholds/ }).click();
  await expect(page.getByLabel("Real leverage high threshold")).toHaveValue("3.5");
  expect(state.channels.version).toBe(4);
});

test("Invalid thresholds and invalid channels block their own saves", async ({ page }) => {
  const state = await fixture(page);
  await page.goto(`/p/${portfolioId}/risk/config`);

  const thresholdsPanel = page.getByRole("tabpanel", { name: "Portfolio thresholds" });
  await page.getByLabel("Real leverage medium threshold").fill("3");
  await page.getByLabel("Real leverage high threshold").fill("3");
  await page.getByRole("button", { name: "Save thresholds", exact: true }).click();
  await expect(thresholdsPanel.getByText("Must be below the high threshold.")).toBeVisible();
  await expect(page.getByLabel("Real leverage medium threshold")).toBeFocused();
  expect(state.thresholdWrites).toHaveLength(0);

  // Liquidation distance is the inverted pair: its medium threshold must be
  // above the high threshold.
  await page.getByLabel("Real leverage high threshold").fill("4");
  await page.getByLabel("Liquidation distance medium threshold").fill("20");
  await page.getByLabel("Liquidation distance high threshold").fill("50");
  await page.getByRole("button", { name: "Save thresholds", exact: true }).click();
  await expect(thresholdsPanel.getByText("Must be above the high threshold.")).toBeVisible();
  await expect(page.getByLabel("Liquidation distance medium threshold")).toBeFocused();
  expect(state.thresholdWrites).toHaveLength(0);

  // A channel save is independent of the threshold draft on the other tab.
  await page.getByRole("tab", { name: "User alert channels", exact: true }).click();
  const channelsPanel = page.getByRole("tabpanel", { name: "User alert channels" });
  const warning = channelRegion(page, "Warning channel");
  await warning.getByText("Send MEDIUM risk alerts to Telegram").click();
  await page.getByRole("button", { name: "Save channels", exact: true }).click();
  await expect(channelsPanel.getByText("Enter a chat ID for this channel.")).toBeVisible();
  await expect(channelsPanel.getByText("Enter a bot token for this channel.")).toBeVisible();
  await expect(warning.getByLabel("Warning channel bot token", { exact: true })).toBeFocused();
  expect(state.channelWrites).toHaveLength(0);

  await warning.getByLabel("Chat ID", { exact: true }).fill("@plutus_warn");
  await warning.getByLabel("Warning channel bot token", { exact: true }).fill("123456:new-token");
  await page.getByRole("button", { name: "Save channels", exact: true }).click();
  await expect.poll(() => state.channelWrites.length).toBe(1);
  expect(state.channelWrites[0]?.body.channels.warning.chatId).toBe("@plutus_warn");
  expect(state.channelWrites[0]?.body.channels.warning.token).toBe("123456:new-token");
  expect(state.thresholdWrites).toHaveLength(0);

  await page.getByRole("tab", { name: /Portfolio thresholds/ }).click();
  await expect(page.getByLabel("Real leverage medium threshold")).toHaveValue("3");
  await expect(page.getByLabel("Liquidation distance medium threshold")).toHaveValue("20");
});

test("Each channel tests its stored token and a typed replacement", async ({ page }) => {
  const state = await fixture(page, {
    channels: channels({
      version: 1,
      channels: {
        warning: channelConfig({
          enabled: true,
          chatId: "@plutus_warn",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        }),
        critical: channelConfig({
          enabled: true,
          chatId: "@plutus_critical",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        }),
      },
    }),
  });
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

test("Risk config exposes channel and field help", async ({ page }) => {
  await fixture(page, {
    channels: channels({
      channels: {
        warning: channelConfig({
          enabled: true,
          chatId: "@plutus_warn",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        }),
        critical: channelConfig(),
      },
    }),
  });
  await page.goto(`/p/${portfolioId}/risk/config?tab=channels`);

  await page.getByRole("button", { name: "Warning channel", exact: true }).click();
  await expect(page.getByRole("tooltip")).toContainText(
    "Delivers accounts at MEDIUM risk. One message per portfolio per cycle.",
  );
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: "About bot token", exact: true }).first().click();
  await expect(page.getByRole("tooltip")).toContainText(
    "Enter the BotFather token as id:secret. It is stored sealed and never returned by the API.",
  );
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: "About chat ID", exact: true }).first().click();
  await expect(page.getByRole("tooltip")).toContainText(
    "Numeric group or channel ID, or @username for a public channel.",
  );
});

test("A threshold conflict reloads only the threshold form", async ({ page }) => {
  const state = await fixture(page, {
    thresholds: thresholds({ version: 3 }),
    channels: channels({
      version: 1,
      channels: {
        warning: channelConfig({
          enabled: true,
          chatId: "@plutus_warn",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        }),
        critical: channelConfig(),
      },
    }),
  });
  await page.goto(`/p/${portfolioId}/risk/config`);

  await page.getByLabel("Real leverage high threshold").fill("4");
  state.thresholdsConflict = true;
  await page.getByRole("button", { name: "Save thresholds", exact: true }).click();
  await expect(
    page.getByText("These thresholds changed elsewhere. Reload the latest values before saving."),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Save thresholds", exact: true })).toBeDisabled();
  await expect(page.getByLabel("Real leverage high threshold")).toHaveValue("4");

  await page.getByRole("tab", { name: "User alert channels", exact: true }).click();
  const warning = channelRegion(page, "Warning channel");
  await warning.getByLabel("Chat ID", { exact: true }).fill("@unsaved");
  await page.getByRole("tab", { name: /Portfolio thresholds/ }).click();

  state.thresholdsConflict = false;
  await page.getByRole("button", { name: "Reload", exact: true }).click();
  await expect(page.getByRole("button", { name: "Save thresholds", exact: true })).toBeEnabled();
  await expect(page.getByLabel("Real leverage high threshold")).toHaveValue("3");

  await page.getByRole("tab", { name: /User alert channels/ }).click();
  await expect(
    channelRegion(page, "Warning channel").getByLabel("Chat ID", { exact: true }),
  ).toHaveValue("@unsaved");
});

test("A channel conflict reloads only the channel form", async ({ page }) => {
  const state = await fixture(page, {
    thresholds: thresholds({ version: 2 }),
    channels: channels({ version: 4 }),
  });
  await page.goto(`/p/${portfolioId}/risk/config?tab=channels`);

  await channelRegion(page, "Warning channel")
    .getByLabel("Chat ID", { exact: true })
    .fill("@unsaved");
  state.channelsConflict = true;
  await page.getByRole("button", { name: "Save channels", exact: true }).click();
  await expect(
    page.getByText(
      "These alert channels changed elsewhere. Reload the latest values before saving.",
    ),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Save channels", exact: true })).toBeDisabled();
  await expect(
    channelRegion(page, "Warning channel").getByLabel("Chat ID", { exact: true }),
  ).toHaveValue("@unsaved");

  state.channelsConflict = false;
  await page.getByRole("button", { name: "Reload", exact: true }).click();
  await expect(page.getByRole("button", { name: "Save channels", exact: true })).toBeEnabled();
  await expect(
    channelRegion(page, "Warning channel").getByLabel("Chat ID", { exact: true }),
  ).toHaveValue("");
});

test("A token save without the master key focuses the token field", async ({ page }) => {
  const state = await fixture(page, { channels: channels({ version: 1 }) });
  state.unavailable = true;
  await page.goto(`/p/${portfolioId}/risk/config?tab=channels`);

  const critical = channelRegion(page, "Critical channel");
  await critical.getByText("Send HIGH risk alerts to Telegram").click();
  await critical.getByLabel("Chat ID", { exact: true }).fill("@plutus_critical");
  await critical
    .getByLabel("Critical channel bot token", { exact: true })
    .fill("123456:new-secret");
  await page.getByRole("button", { name: "Save channels", exact: true }).click();

  await expect(
    page.getByText(/The instance master key is required to store the bot token/),
  ).toBeVisible();
  await expect(critical.getByLabel("Critical channel bot token", { exact: true })).toBeFocused();
  expect(state.channels.version).toBe(1);
});

test("Both submitted tokens stay editable when the master key is missing", async ({ page }) => {
  const state = await fixture(page, { channels: channels({ version: 1 }) });
  state.unavailable = true;
  await page.goto(`/p/${portfolioId}/risk/config?tab=channels`);

  const warning = channelRegion(page, "Warning channel");
  const critical = channelRegion(page, "Critical channel");
  await warning.getByText("Send MEDIUM risk alerts to Telegram").click();
  await warning.getByLabel("Chat ID", { exact: true }).fill("@plutus_warn");
  await warning
    .getByLabel("Warning channel bot token", { exact: true })
    .fill("123456:warning-secret");
  await critical.getByText("Send HIGH risk alerts to Telegram").click();
  await critical.getByLabel("Chat ID", { exact: true }).fill("@plutus_critical");
  await critical
    .getByLabel("Critical channel bot token", { exact: true })
    .fill("654321:critical-secret");
  await page.getByRole("button", { name: "Save channels", exact: true }).click();

  await expect(
    warning.getByText(/The instance master key is required to store the bot token/),
  ).toBeVisible();
  await expect(
    critical.getByText(/The instance master key is required to store the bot token/),
  ).toBeVisible();
  await expect(warning.getByLabel("Warning channel bot token", { exact: true })).toBeFocused();
  expect(state.channels.version).toBe(1);
});

test("Risk config stays contained at 375px dark", async ({ page }) => {
  await fixture(page, {
    thresholds: thresholds({ version: 1 }),
    channels: channels({
      version: 1,
      channels: {
        warning: channelConfig({
          enabled: true,
          chatId: "@plutus_warn",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        }),
        critical: channelConfig({
          enabled: true,
          chatId: "@plutus_critical",
          tokenConfigured: true,
          tokenSetAt: "2026-10-01T00:00:00Z",
        }),
      },
    }),
  });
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

  await page.getByRole("tab", { name: "User alert channels", exact: true }).click();
  await expect(page.getByRole("button", { name: "Send test message" }).first()).toBeVisible();
  expect(await overflow()).toBeLessThanOrEqual(0);
});
