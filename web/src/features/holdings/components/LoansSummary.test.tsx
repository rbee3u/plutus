import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { ReadContext } from "@/api";
import { LoansSummary } from "./LoansSummary";

const context: ReadContext = {
  portfolioId: "portfolio",
  timezone: "Asia/Shanghai",
  cycleId: "cycle",
  evaluatedAt: "2026-11-24T05:01:00Z",
};

function render(completeness: "complete" | "incomplete" = "incomplete") {
  return renderToStaticMarkup(
    <LoansSummary
      context={context}
      total={2}
      completeness={completeness}
      freshness={completeness === "complete" ? "fresh" : "stale"}
    />,
  );
}

describe("LoansSummary", () => {
  it("shows count, state, and evaluation time without a platform summary or explanation", () => {
    const html = render();
    expect(html).toContain("2");
    expect(html).toContain("Loan positions");
    expect(html).toContain("Incomplete");
    expect(html).toContain("Stale");
    expect(html).toContain("Evaluated 2026-11-24 13:01 · Asia/Shanghai");
    expect(html).not.toContain("platforms ·");
    expect(html).not.toContain("How it works");
    expect(html).not.toContain("LTV is the current debt");
  });
});
