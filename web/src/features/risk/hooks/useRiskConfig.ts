import { getPortfolioRiskThresholds, getRiskChannels, keys, unwrapOrRedirect } from "@/api";
import { useSessionScope } from "@/shared/lib/session";
import { useQuery } from "@tanstack/react-query";

/** Portfolio thresholds, read once per portfolio entry; saves replace the cached baseline. */
export function useRiskThresholds(portfolioId: string) {
  const { userId, redirect } = useSessionScope();
  return useQuery({
    queryKey: keys.riskThresholds(userId, portfolioId),
    enabled: Boolean(userId && portfolioId),
    staleTime: Infinity,
    queryFn: async () =>
      unwrapOrRedirect(await getPortfolioRiskThresholds({ path: { portfolioId } }), redirect),
  });
}

/** User-level alert channels, shared by every portfolio. */
export function useRiskChannels() {
  const { userId, redirect } = useSessionScope();
  return useQuery({
    queryKey: keys.riskChannels(userId),
    enabled: Boolean(userId),
    staleTime: Infinity,
    queryFn: async () => unwrapOrRedirect(await getRiskChannels(), redirect),
  });
}
