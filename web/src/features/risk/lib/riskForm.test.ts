import { describe, expect, it } from "vitest";
import {
  chatIdError,
  CHAT_ID_MESSAGE,
  INVERTED_ORDER_MESSAGE,
  invertedThresholdOrderError,
  leverageThresholdError,
  LEVERAGE_MESSAGE,
  ORDER_MESSAGE,
  percentToRatio,
  RATE_MESSAGE,
  rateThresholdError,
  ratioToPercent,
  thresholdOrderError,
  tokenError,
  TOKEN_MESSAGE,
} from "./riskForm";

describe("leverage threshold validation", () => {
  it.each(["0.1", "2", "3.5", "100", "0003.50"])("accepts %s", (value) => {
    expect(leverageThresholdError(value)).toBeNull();
  });

  it.each(["", "0", "0.09", "100.01", "3.123", ".5", "-1", "abc", "1,5"])("rejects %s", (value) => {
    expect(leverageThresholdError(value)).toBe(LEVERAGE_MESSAGE);
  });
});

describe("rate threshold validation", () => {
  it.each(["0.01", "2.5", "10", "1000", "1000.00", "9.99", "50", "70"])("accepts %s", (value) => {
    expect(rateThresholdError(value)).toBeNull();
  });

  it.each(["", "0", "0.009", "1000.01", "2.501", "0.001", "10000", ".5", "-0.1", "abc"])(
    "rejects %s",
    (value) => {
      expect(rateThresholdError(value)).toBe(RATE_MESSAGE);
    },
  );
});

describe("rate editor conversion", () => {
  it("shows API fractions as percentages", () => {
    expect(ratioToPercent("0.0001")).toBe("0.01");
    expect(ratioToPercent("0.025")).toBe("2.5");
    expect(ratioToPercent("0.1")).toBe("10");
    expect(ratioToPercent("0.5")).toBe("50");
    expect(ratioToPercent("10")).toBe("1000");
  });

  it("saves editor percentages as API fractions", () => {
    expect(percentToRatio("0.01")).toBe("0.0001");
    expect(percentToRatio("2.5")).toBe("0.025");
    expect(percentToRatio("10")).toBe("0.1");
    expect(percentToRatio("50")).toBe("0.5");
    expect(percentToRatio("1000")).toBe("10");
  });

  it("leaves malformed values for validation to reject", () => {
    expect(ratioToPercent("abc")).toBe("abc");
    expect(percentToRatio("abc")).toBe("abc");
  });
});

describe("threshold order", () => {
  it("requires the medium threshold to stay below the high threshold", () => {
    expect(thresholdOrderError("2", "3")).toBeNull();
    expect(thresholdOrderError("3", "3")).toBe(ORDER_MESSAGE);
    expect(thresholdOrderError("4", "3")).toBe(ORDER_MESSAGE);
    expect(thresholdOrderError("0.03", "0.1")).toBeNull();
    expect(thresholdOrderError("0.1", "0.1")).toBe(ORDER_MESSAGE);
  });

  it("does not invent an order error for unparseable or empty input", () => {
    expect(thresholdOrderError("abc", "3")).toBeNull();
    expect(thresholdOrderError("3", "")).toBeNull();
    expect(thresholdOrderError("", "3")).toBeNull();
  });
});

describe("inverted threshold order", () => {
  it("requires the medium threshold to stay above the high threshold", () => {
    expect(invertedThresholdOrderError("0.5", "0.2")).toBeNull();
    expect(invertedThresholdOrderError("0.5", "0.5")).toBe(INVERTED_ORDER_MESSAGE);
    expect(invertedThresholdOrderError("0.2", "0.5")).toBe(INVERTED_ORDER_MESSAGE);
  });

  it("does not invent an order error for unparseable or empty input", () => {
    expect(invertedThresholdOrderError("abc", "0.2")).toBeNull();
    expect(invertedThresholdOrderError("0.5", "")).toBeNull();
    expect(invertedThresholdOrderError("", "0.2")).toBeNull();
  });
});

describe("risk chat validation", () => {
  it("allows an empty chat id only while a channel is off", () => {
    expect(chatIdError("", false)).toBeNull();
    expect(chatIdError("  ", true)).toBe("Enter a chat ID for this channel.");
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
    expect(tokenError("", true)).toBe("Enter a bot token for this channel.");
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
