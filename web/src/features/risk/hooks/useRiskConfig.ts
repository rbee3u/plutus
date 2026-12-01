import { getRiskConfig, keys, unwrapOrRedirect } from "@/api";
import { useSessionScope } from "@/shared/lib/session";
import { useQuery } from "@tanstack/react-query";

/** Owner-scoped settings, read once per page entry; saves replace the cached baseline. */
export function useRiskConfig() {
  const { userId, redirect } = useSessionScope();
  return useQuery({
    queryKey: keys.riskConfig(userId),
    enabled: Boolean(userId),
    staleTime: Infinity,
    queryFn: async () => unwrapOrRedirect(await getRiskConfig(), redirect),
  });
}
