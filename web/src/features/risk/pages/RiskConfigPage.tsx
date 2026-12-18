import { keys } from "@/api";
import { PortfolioThresholdsForm } from "@/features/risk/components/PortfolioThresholdsForm";
import { UserAlertChannelsForm } from "@/features/risk/components/UserAlertChannelsForm";
import { useRiskChannels, useRiskThresholds } from "@/features/risk/hooks/useRiskConfig";
import { useSessionScope } from "@/shared/lib/session";
import { usePortfolios } from "@/shared/lib/usePortfolios";
import { QueryRecovery } from "@/shared/ui/QueryRecovery";
import { SegmentedControl } from "@/shared/ui/SegmentedControl";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useParams, useSearchParams } from "react-router";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

type ConfigTab = "thresholds" | "channels";

const LEAD =
  "Portfolio thresholds set when an account in this portfolio counts as medium or high risk. User alert channels set where alerts for every portfolio are delivered. Each section saves separately: threshold changes reach this portfolio's Overview on its next read, and channel changes reach the next Telegram alert.";

export function RiskConfigPage() {
  const { portfolioId = "" } = useParams();
  const { userId } = useSessionScope();
  const queryClient = useQueryClient();
  const thresholdsQuery = useRiskThresholds(portfolioId);
  const channelsQuery = useRiskChannels();
  const portfoliosQuery = usePortfolios();
  const [searchParams, setSearchParams] = useSearchParams();
  const [thresholdsDirty, setThresholdsDirty] = useState(false);
  const [channelsDirty, setChannelsDirty] = useState(false);
  const tab: ConfigTab = searchParams.get("tab") === "channels" ? "channels" : "thresholds";
  const portfolioName = portfoliosQuery.data?.items.find((item) => item.id === portfolioId)?.name;

  function selectTab(next: ConfigTab) {
    const params = new URLSearchParams(searchParams);
    params.set("tab", next);
    setSearchParams(params, { replace: true });
  }

  return (
    <section className={styles.page}>
      <p className={shared.lead}>{LEAD}</p>

      <SegmentedControl<ConfigTab>
        value={tab}
        onChange={selectTab}
        label="Risk configuration sections"
        options={[
          {
            value: "thresholds",
            label: "Portfolio thresholds",
            dirty: tab !== "thresholds" && thresholdsDirty,
          },
          {
            value: "channels",
            label: "User alert channels",
            dirty: tab !== "channels" && channelsDirty,
          },
        ]}
      />

      <div role="tabpanel" aria-label="Portfolio thresholds" hidden={tab !== "thresholds"}>
        <QueryRecovery
          query={thresholdsQuery}
          fallback="Portfolio thresholds could not be loaded."
        />
        {thresholdsQuery.data ? (
          <PortfolioThresholdsForm
            portfolioId={portfolioId}
            portfolioName={portfolioName}
            initial={thresholdsQuery.data}
            onSaved={(next) => {
              queryClient.setQueryData(keys.riskThresholds(userId, portfolioId), next);
            }}
            onReload={async () => {
              const result = await thresholdsQuery.refetch();
              if (result.error) throw result.error;
              if (!result.data) throw new Error("Portfolio thresholds could not be loaded.");
              return result.data;
            }}
            onDirtyChange={setThresholdsDirty}
          />
        ) : thresholdsQuery.isPending ? (
          <p className={shared.muted}>Loading portfolio thresholds.</p>
        ) : null}
      </div>

      <div role="tabpanel" aria-label="User alert channels" hidden={tab !== "channels"}>
        <QueryRecovery query={channelsQuery} fallback="Alert channels could not be loaded." />
        {channelsQuery.data ? (
          <UserAlertChannelsForm
            initial={channelsQuery.data}
            onSaved={(next) => {
              queryClient.setQueryData(keys.riskChannels(userId), next);
            }}
            onReload={async () => {
              const result = await channelsQuery.refetch();
              if (result.error) throw result.error;
              if (!result.data) throw new Error("Alert channels could not be loaded.");
              return result.data;
            }}
            onDirtyChange={setChannelsDirty}
          />
        ) : channelsQuery.isPending ? (
          <p className={shared.muted}>Loading alert channels.</p>
        ) : null}
      </div>
    </section>
  );
}
