export type RiskField = "leverageThreshold" | "chatId" | "token";

export type RiskFieldErrors = Partial<Record<RiskField, string>>;

export const THRESHOLD_MESSAGE = "Enter a threshold between 0.1 and 100 with up to two decimals.";
export const CHAT_ID_MESSAGE = "Enter a numeric chat ID or an @username.";
export const TOKEN_MESSAGE = "Enter the Telegram bot token from BotFather in the form id:secret.";

const THRESHOLD_PATTERN = /^\d+(?:\.\d{1,2})?$/;
const NUMERIC_CHAT_ID = /^-?\d{1,20}$/;
const USERNAME_CHAT_ID = /^@[A-Za-z][A-Za-z0-9_]{4,31}$/;
const TOKEN_PATTERN = /^\d+:[A-Za-z0-9_-]+$/;

/** Matches the server's 0.1 to 100 threshold with at most two decimals. */
export function thresholdError(value: string): string | null {
  const trimmed = value.trim();
  if (!THRESHOLD_PATTERN.test(trimmed)) return THRESHOLD_MESSAGE;
  const parsed = Number(trimmed);
  return parsed >= 0.1 && parsed <= 100 ? null : THRESHOLD_MESSAGE;
}

/** Empty is allowed while alerts are off; an alert with no chat id is not. */
export function chatIdError(value: string, required: boolean): string | null {
  const trimmed = value.trim();
  if (trimmed === "") {
    return required ? "Enter a chat ID for the Telegram alert." : null;
  }
  if (trimmed.length > 64) return "Chat ID is too long.";
  return NUMERIC_CHAT_ID.test(trimmed) || USERNAME_CHAT_ID.test(trimmed) ? null : CHAT_ID_MESSAGE;
}

/** Empty keeps the stored token when one exists; otherwise an enabled alert needs one. */
export function tokenError(value: string, required: boolean): string | null {
  const trimmed = value.trim();
  if (trimmed === "") {
    return required ? "Enter a bot token for the Telegram alert." : null;
  }
  if (trimmed.length > 512) return TOKEN_MESSAGE;
  return TOKEN_PATTERN.test(trimmed) ? null : TOKEN_MESSAGE;
}
