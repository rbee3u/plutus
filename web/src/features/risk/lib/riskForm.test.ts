import { describe, expect, it } from "vitest";
import {
  chatIdError,
  CHAT_ID_MESSAGE,
  THRESHOLD_MESSAGE,
  thresholdError,
  tokenError,
  TOKEN_MESSAGE,
} from "./riskForm";

describe("risk threshold validation", () => {
  it.each(["0.1", "3", "3.5", "100", "0003.50"])("accepts %s", (value) => {
    expect(thresholdError(value)).toBeNull();
  });

  it.each(["", "0", "0.09", "100.01", "3.123", ".5", "-1", "abc", "1,5"])("rejects %s", (value) => {
    expect(thresholdError(value)).toBe(THRESHOLD_MESSAGE);
  });
});

describe("risk chat validation", () => {
  it("allows an empty chat id only while alerts are off", () => {
    expect(chatIdError("", false)).toBeNull();
    expect(chatIdError("  ", true)).toBe("Enter a chat ID for the Telegram alert.");
  });

  it.each(["-1001234567890", "123", "@my_channel"])("accepts %s", (value) => {
    expect(chatIdError(value, true)).toBeNull();
  });

  it.each(["channel", "@a", "@1nope", "123 456"])("rejects %s", (value) => {
    expect(chatIdError(value, true)).toBe(CHAT_ID_MESSAGE);
  });
});

describe("risk token validation", () => {
  it("allows an empty token only when a stored token is available", () => {
    expect(tokenError("", false)).toBeNull();
    expect(tokenError("", true)).toBe("Enter a bot token for the Telegram alert.");
  });

  it("accepts one colon without whitespace", () => {
    expect(tokenError("123456:ABC-def", true)).toBeNull();
    expect(tokenError("123456789:AAHfoo_bar-baz", true)).toBeNull();
  });

  it.each([
    "123456",
    "a:b:c",
    ":abc",
    "abc:",
    "123 456:abc",
    "abc:def",
    "123:abc/def",
    "123:abc?def",
  ])("rejects %s", (value) => {
    expect(tokenError(value, false)).toBe(TOKEN_MESSAGE);
  });
});
