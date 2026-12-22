import { parseDecimal } from "@/shared/lib/amount";

export type RiskField =
  | "leverageMedium"
  | "leverageHigh"
  | "mmrMedium"
  | "mmrHigh"
  | "distanceMedium"
  | "distanceHigh"
  | "ltvMedium"
  | "ltvHigh"
  | "warningChatId"
  | "warningToken"
  | "criticalChatId"
  | "criticalToken";

export type RiskFieldErrors = Partial<Record<RiskField, string>>;

export const LEVERAGE_MESSAGE = "Enter 0.1 to 100 with up to 2 decimals.";
export const RATE_MESSAGE = "Enter 0.01 to 1000 with up to 2 decimals.";
export const ORDER_MESSAGE = "Must be below the high threshold.";
export const INVERTED_ORDER_MESSAGE = "Must be above the high threshold.";
export const CHAT_ID_MESSAGE = "Enter a numeric chat ID or an @username.";
export const TOKEN_MESSAGE = "Enter the Telegram bot token from BotFather in the form id:secret.";

const LEVERAGE_PATTERN = /^\d+(?:\.\d{1,2})?$/;
const RATE_PATTERN = /^\d+(?:\.\d{1,2})?$/;
const NUMERIC_CHAT_ID = /^-?\d{1,20}$/;
const USERNAME_CHAT_ID = /^@[A-Za-z][A-Za-z0-9_]{4,31}$/;
const TOKEN_PATTERN = /^\d+:[A-Za-z0-9_-]+$/;

/** Leverage thresholds accept 0.1 to 100 with at most two decimals. */
export function leverageThresholdError(value: string): string | null {
  const trimmed = value.trim();
  if (!LEVERAGE_PATTERN.test(trimmed)) return LEVERAGE_MESSAGE;
  const parsed = Number(trimmed);
  return parsed >= 0.1 && parsed <= 100 ? null : LEVERAGE_MESSAGE;
}

/** MMR, liquidation distance, and loan LTV accept 0.01 to 1000 percent with at most two decimals. */
export function rateThresholdError(value: string): string | null {
  const trimmed = value.trim();
  if (!RATE_PATTERN.test(trimmed)) return RATE_MESSAGE;
  const parsed = Number(trimmed);
  return parsed >= 0.01 && parsed <= 1000 ? null : RATE_MESSAGE;
}

/** The API stores MMR, distance, and LTV as fractions; the editor shows percentages. */
export function ratioToPercent(value: string): string {
  const parsed = parseDecimal(value);
  return parsed ? parsed.times(100).toFixed() : value;
}

/** The editor shows percentages; the API stores fractions. */
export function percentToRatio(value: string): string {
  const parsed = parseDecimal(value);
  return parsed ? parsed.dividedBy(100).toFixed() : value;
}

/** The medium threshold must stay strictly below the high threshold. */
export function thresholdOrderError(medium: string, high: string): string | null {
  const mediumText = medium.trim();
  const highText = high.trim();
  if (mediumText === "" || highText === "") return null;
  const mediumValue = Number(mediumText);
  const highValue = Number(highText);
  if (!Number.isFinite(mediumValue) || !Number.isFinite(highValue)) return null;
  return mediumValue >= highValue ? ORDER_MESSAGE : null;
}

/** Liquidation distance is rated at or below, so its medium threshold is the larger one. */
export function invertedThresholdOrderError(medium: string, high: string): string | null {
  const mediumText = medium.trim();
  const highText = high.trim();
  if (mediumText === "" || highText === "") return null;
  const mediumValue = Number(mediumText);
  const highValue = Number(highText);
  if (!Number.isFinite(mediumValue) || !Number.isFinite(highValue)) return null;
  return mediumValue <= highValue ? INVERTED_ORDER_MESSAGE : null;
}

/** Empty is allowed while a channel is off; an enabled channel needs a chat id. */
export function chatIdError(value: string, required: boolean): string | null {
  const trimmed = value.trim();
  if (trimmed === "") {
    return required ? "Enter a chat ID for this channel." : null;
  }
  if (trimmed.length > 64) return "Chat ID is too long.";
  return NUMERIC_CHAT_ID.test(trimmed) || USERNAME_CHAT_ID.test(trimmed) ? null : CHAT_ID_MESSAGE;
}

/** Empty keeps the stored token when one exists; an enabled channel needs one. */
export function tokenError(value: string, required: boolean): string | null {
  const trimmed = value.trim();
  if (trimmed === "") {
    return required ? "Enter a bot token for this channel." : null;
  }
  if (trimmed.length > 512) return TOKEN_MESSAGE;
  return TOKEN_PATTERN.test(trimmed) ? null : TOKEN_MESSAGE;
}
