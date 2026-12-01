import { mockApi } from "./support/api";
import { sessionFixture } from "./support/session";
import { expect, test, type Page } from "@playwright/test";
import type {
  PutRiskConfigRequest,
  RiskConfig,
  RiskTelegramTestResult,
} from "../src/api/generated/types.gen";

const portfolioId = "00000000-0000-7000-8000-000000000001";
const path = "/api/v1/risk/config";
const testPath = "/api/v1/risk/config/telegram/test";

type Write = { version: string | undefined; body: PutRiskConfigRequest };
type TestRequest = { chatId: string; token?: string };

function config(overrides: Partial<RiskConfig> = {}): RiskConfig {
  return {
    leverageThreshold: "3",
    telegram: {
      enabled: false,
      chatId: "",
      tokenConfigured: false,
      tokenSetAt: null,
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
          state.writes.push({
            version: request.headers()["if-edit-version"],
            body: request.postDataJSON() as PutRiskConfigRequest,
          });
          if (state.conflict) {
            return route.fulfill({ status: 412, json: { detail: "Version conflict" } });
          }
          if (state.unavailable && state.writes.at(-1)?.body.telegram.token) {
            return route.fulfill({
              status: 503,
              json: {
                detail:
                  "The instance master key is required to store the bot token. Clear the token to save the other settings.",
              },
            });
          }
          const body = state.writes.at(-1)!.body;
          state.config = {
            leverageThreshold: body.leverageThreshold,
            telegram: {
              enabled: body.telegram.enabled,
              chatId: body.telegram.chatId,
              tokenConfigured:
                Boolean(body.telegram.token) || state.config.telegram.tokenConfigured,
              tokenSetAt: body.telegram.token
                ? "2026-10-03T10:00:00Z"
                : state.config.telegram.tokenSetAt,
            },
            version: state.config.version + 1,
            updatedAt: "2026-10-03T10:00:00Z",
          };
          return route.fulfill({ json: state.config });
        }
      }
      if (url === testPath && request.method() === "POST") {
        state.tests.push(request.postDataJSON() as TestRequest);
        if (state.testFailure) {
          return route.fulfill({
            status: 422,
            json: { detail: "Bad Request: chat not found" },
          });
        }
        return route.fulfill({
          json: {
            messageId: 41,
            chatTitle: "Plutus alerts",
            botUsername: "plutus_bot",
            sentAt: "2026-10-03T10:15:00Z",
          } satisfies RiskTelegramTestResult,
        });
      }
      return route.fallback();
    },
  );
  return state;
}

test("Risk config seeds from the response, saves with the loaded version, and omits an untouched token", async ({
  page,
}) => {
  const state = await fixture(
    page,
    config({
      version: 2,
      leverageThreshold: "3",
      telegram: {
        enabled: false,
        chatId: "-1001234567890",
        tokenConfigured: true,
        tokenSetAt: "2026-10-01T00:00:00Z",
      },
    }),
  );
  await page.goto(`/p/${portfolioId}/risk/config`);

  await expect(page.getByRole("heading", { name: "Risk", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Config", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(page.getByText(/One threshold drives both the Overview warning/)).toBeVisible();
  await expect(page.getByRole("heading", { name: "Leverage", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Telegram alerts", exact: true })).toBeVisible();
  await expect(page.getByText("Configured", { exact: true })).toBeVisible();
  await expect(page.getByText(/Sealed with the instance master key · updated /)).toBeVisible();

  const threshold = page.getByLabel("High-leverage threshold", { exact: true });
  const chat = page.getByLabel("Chat ID", { exact: true });
  await expect(threshold).toHaveValue("3");
  await expect(chat).toHaveValue("-1001234567890");

  await threshold.fill("3.5");
  await chat.fill("@plutus_alerts");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(page.getByRole("status")).toContainText("Saved just now");
  expect(state.writes).toHaveLength(1);
  expect(state.writes[0]?.version).toBe("2");
  expect(state.writes[0]?.body).toEqual({
    leverageThreshold: "3.5",
    telegram: { enabled: false, chatId: "@plutus_alerts" },
  });
  expect(state.writes[0]?.body.telegram).not.toHaveProperty("token");
});

test("Replacing a stored token stages it for the form save and never echoes it before the write", async ({
  page,
}) => {
  const state = await fixture(
    page,
    config({
      version: 4,
      telegram: {
        enabled: true,
        chatId: "-1001234567890",
        tokenConfigured: true,
        tokenSetAt: "2026-10-01T00:00:00Z",
      },
    }),
  );
  await page.goto(`/p/${portfolioId}/risk/config`);

  await page.getByRole("button", { name: "Replace", exact: true }).click();
  const token = page.getByLabel("Bot token", { exact: true });
  await expect(token).toHaveValue("");
  await token.fill("123456:new-secret");

  await page.getByRole("button", { name: "Use token", exact: true }).click();
  await expect(page.getByText("Configured", { exact: true })).toBeVisible();
  await expect(page.getByText(/A replacement token is ready/)).toBeVisible();

  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("status")).toContainText("Saved just now");
  expect(state.writes).toHaveLength(1);
  expect(state.writes[0]?.body.telegram.token).toBe("123456:new-secret");

  await page.getByRole("button", { name: "Replace", exact: true }).click();
  await expect(page.getByLabel("Bot token", { exact: true })).toHaveValue("");

  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(page.getByText("Configured", { exact: true })).toBeVisible();
});

test("Cancel discards a replacement without writing", async ({ page }) => {
  const state = await fixture(
    page,
    config({
      version: 1,
      telegram: {
        enabled: false,
        chatId: "-1001234567890",
        tokenConfigured: true,
        tokenSetAt: "2026-10-01T00:00:00Z",
      },
    }),
  );
  await page.goto(`/p/${portfolioId}/risk/config`);

  await page.getByRole("button", { name: "Replace", exact: true }).click();
  await page.getByLabel("Bot token", { exact: true }).fill("123456:discarded");
  await page.getByRole("button", { name: "Cancel", exact: true }).click();

  await expect(page.getByText("Configured", { exact: true })).toBeVisible();
  expect(state.writes).toHaveLength(0);
});

test("Send test message uses the current form values, reports success, and shows a rejection", async ({
  page,
}) => {
  const state = await fixture(
    page,
    config({
      version: 2,
      telegram: {
        enabled: false,
        chatId: "-1001234567890",
        tokenConfigured: true,
        tokenSetAt: "2026-10-01T00:00:00Z",
      },
    }),
  );
  await page.goto(`/p/${portfolioId}/risk/config`);

  await page.getByLabel("Chat ID", { exact: true }).fill("@plutus_alerts");
  await page.getByRole("button", { name: "Send test message", exact: true }).click();

  await expect(
    page.getByRole("status").filter({ hasText: 'Delivered to "Plutus alerts"' }),
  ).toHaveText(/Delivered to "Plutus alerts" at \d{2}:\d{2} · message 41 · @plutus_bot/);
  expect(state.tests).toEqual([{ chatId: "@plutus_alerts" }]);
  expect(state.writes).toHaveLength(0);

  state.testFailure = true;
  await page.getByRole("button", { name: "Send test message", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("The test message was rejected.");
  await expect(page.getByRole("alert")).toContainText("Bad Request: chat not found");
});

test("Enabling alerts requires a token and then saves the switch", async ({ page }) => {
  const state = await fixture(
    page,
    config({
      version: 1,
      telegram: {
        enabled: false,
        chatId: "-1001234567890",
        tokenConfigured: false,
        tokenSetAt: null,
      },
    }),
  );
  await page.goto(`/p/${portfolioId}/risk/config`);

  await page.getByText("Send a risk alert after each collection cycle", { exact: true }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(page.getByText("Enter a bot token for the Telegram alert.")).toBeVisible();
  expect(state.writes).toHaveLength(0);

  await page.getByLabel("Bot token", { exact: true }).fill("123456:new-secret");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("status")).toContainText("Saved just now");
  expect(state.writes[0]?.body.telegram).toEqual({
    enabled: true,
    chatId: "-1001234567890",
    token: "123456:new-secret",
  });
});

test("A test can use a typed token before it is saved", async ({ page }) => {
  const state = await fixture(
    page,
    config({
      version: 2,
      telegram: {
        enabled: false,
        chatId: "-1001234567890",
        tokenConfigured: true,
        tokenSetAt: "2026-10-01T00:00:00Z",
      },
    }),
  );
  await page.goto(`/p/${portfolioId}/risk/config`);

  await page.getByRole("button", { name: "Replace", exact: true }).click();
  await page.getByLabel("Bot token", { exact: true }).fill("123456:typed-secret");
  await page.getByRole("button", { name: "Send test message", exact: true }).click();

  await expect(page.getByText(/Delivered to "Plutus alerts"/)).toBeVisible();
  expect(state.tests).toEqual([{ chatId: "-1001234567890", token: "123456:typed-secret" }]);
  expect(state.writes).toHaveLength(0);
});

test("A conflict blocks saving until Reload replaces the form", async ({ page }) => {
  const state = await fixture(page, config({ version: 2, leverageThreshold: "3" }));
  await page.goto(`/p/${portfolioId}/risk/config`);

  state.conflict = true;
  await page.getByLabel("High-leverage threshold", { exact: true }).fill("5");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(page.getByRole("alert")).toContainText(
    "These settings changed elsewhere. Reload the latest values before saving.",
  );
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeDisabled();

  state.conflict = false;
  state.config = config({
    version: 9,
    leverageThreshold: "7",
    telegram: {
      enabled: false,
      chatId: "@latest_channel",
      tokenConfigured: false,
      tokenSetAt: null,
    },
  });
  await page.getByRole("button", { name: "Reload", exact: true }).click();

  await expect(page.getByLabel("High-leverage threshold", { exact: true })).toHaveValue("7");
  await expect(page.getByLabel("Chat ID", { exact: true })).toHaveValue("@latest_channel");
  await expect(page.getByLabel("Bot token", { exact: true })).toHaveValue("");
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeEnabled();

  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("status")).toContainText("Saved just now");
  expect(state.writes.at(-1)?.version).toBe("9");
});

test("A master-key rejection keeps the token field so the other fields can save after clearing it", async ({
  page,
}) => {
  const state = await fixture(page, config({ version: 1 }));
  state.unavailable = true;
  await page.goto(`/p/${portfolioId}/risk/config`);

  const token = page.getByLabel("Bot token", { exact: true });
  await token.fill("123456:new-secret");
  await page.getByLabel("Chat ID", { exact: true }).fill("-1001234567890");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(page.getByRole("alert")).toContainText(
    "The instance master key is required to store the bot token. Clear the token to save the other settings.",
  );
  await expect(token).toHaveAttribute("aria-invalid", "true");
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeEnabled();

  await token.fill("");
  state.unavailable = false;
  await page.getByLabel("High-leverage threshold", { exact: true }).fill("2.5");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(page.getByRole("status")).toContainText("Saved just now");
  expect(state.writes.at(-1)?.body.telegram).not.toHaveProperty("token");
  expect(state.writes.at(-1)?.body.leverageThreshold).toBe("2.5");
});

test("Validation blocks the write and focuses the first invalid field", async ({ page }) => {
  const state = await fixture(page, config());
  await page.goto(`/p/${portfolioId}/risk/config`);

  const threshold = page.getByLabel("High-leverage threshold", { exact: true });
  await threshold.fill("0");
  await page.getByLabel("Chat ID", { exact: true }).fill("-1001234567890");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await expect(
    page.getByText("Enter a threshold between 0.1 and 100 with up to two decimals."),
  ).toBeVisible();
  await expect(threshold).toHaveAttribute("aria-invalid", "true");
  await expect(threshold).toBeFocused();
  expect(state.writes).toHaveLength(0);
});

test("Risk config stays contained at 375px dark", async ({ page }) => {
  await fixture(
    page,
    config({
      version: 1,
      telegram: {
        enabled: true,
        chatId: "@plutus_alerts",
        tokenConfigured: true,
        tokenSetAt: "2026-10-01T00:00:00Z",
      },
    }),
  );
  await page.setViewportSize({ width: 375, height: 812 });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto(`/p/${portfolioId}/risk/config`);

  await expect(page.getByRole("heading", { name: "Risk", exact: true })).toBeVisible();
  await expect(page.getByLabel("High-leverage threshold", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Send test message", exact: true })).toBeVisible();
  await expect
    .poll(() => page.evaluate(() => document.documentElement.dataset.resolvedTheme))
    .toBe("dark");
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
});
