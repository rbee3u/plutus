import { describe, expect, it } from "vitest";
import { portfolioViewStateKey } from "./viewState";

describe("portfolioViewStateKey", () => {
  it("keys each holdings list view by its short name", () => {
    expect(portfolioViewStateKey("user", "/p/p1/holdings/balances")).toBe(
      JSON.stringify(["user", "p1", "balances"]),
    );
    expect(portfolioViewStateKey("user", "/p/p1/holdings/dual-investment")).toBe(
      JSON.stringify(["user", "p1", "dual-investment"]),
    );
    expect(portfolioViewStateKey("user", "/p/p1/holdings/loans")).toBe(
      JSON.stringify(["user", "p1", "loans"]),
    );
  });

  it("adds the risk exposure list view", () => {
    expect(portfolioViewStateKey("user", "/p/p1/risk/exposure")).toBe(
      JSON.stringify(["user", "p1", "risk-exposure"]),
    );
  });

  it("ignores views without list memory and sessions without a user", () => {
    expect(portfolioViewStateKey("user", "/p/p1/risk/config")).toBeNull();
    expect(portfolioViewStateKey("user", "/p/p1/holdings/exposure")).toBeNull();
    expect(portfolioViewStateKey("user", "/p/p1/holdings")).toBeNull();
    expect(portfolioViewStateKey(undefined, "/p/p1/holdings/balances")).toBeNull();
  });
});
