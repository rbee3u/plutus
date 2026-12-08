import { parseDecimal } from "@/shared/lib/amount";

/**
 * One average-cost edit: `value` is the normalized decimal to send, or null to
 * clear. Empty and zero clear; anything that is not a plain positive decimal is
 * rejected here.
 */
export interface AverageCostInput {
  value: string | null;
  error: string | null;
}

export function parseAverageCostInput(raw: string): AverageCostInput {
  const text = raw.trim();
  if (text === "") return { value: null, error: null };
  if (!/^(\d+\.?\d*|\.\d+)$/.test(text)) {
    return { value: null, error: "Enter a positive number." };
  }
  const cost = parseDecimal(text);
  if (!cost) return { value: null, error: "Enter a positive number." };
  if (cost.isZero()) return { value: null, error: null };
  return { value: cost.toFixed(), error: null };
}
