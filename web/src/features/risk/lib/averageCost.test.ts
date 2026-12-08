import { describe, expect, it } from "vitest";
import { parseAverageCostInput } from "./averageCost";

describe("parseAverageCostInput", () => {
  it("treats empty and zero input as clearing the cost", () => {
    expect(parseAverageCostInput("")).toEqual({ value: null, error: null });
    expect(parseAverageCostInput("   ")).toEqual({ value: null, error: null });
    expect(parseAverageCostInput("0")).toEqual({ value: null, error: null });
    expect(parseAverageCostInput("0.000")).toEqual({ value: null, error: null });
  });

  it("normalizes accepted decimals", () => {
    expect(parseAverageCostInput("61200.5000")).toEqual({ value: "61200.5", error: null });
    expect(parseAverageCostInput(".5")).toEqual({ value: "0.5", error: null });
    expect(parseAverageCostInput("1.")).toEqual({ value: "1", error: null });
    expect(parseAverageCostInput(" 0.000098 ")).toEqual({ value: "0.000098", error: null });
  });

  it("rejects signs, letters, grouping, and lone punctuation", () => {
    for (const raw of ["-1", "+1", "abc", ".", "1e3", "1,000"]) {
      expect(parseAverageCostInput(raw).error).toBe("Enter a positive number.");
    }
  });
});
