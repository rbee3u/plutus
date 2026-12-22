import { keys } from "@/api";
import { PortfolioThresholdsForm } from "@/features/risk/components/PortfolioThresholdsForm";
import { UserAlertChannelsForm } from "@/features/risk/components/UserAlertChannelsForm";
import { useRiskChannels, useRiskThresholds } from "@/features/risk/hooks/useRiskConfig";
import { iconSize } from "@/shared/icons/iconSizes";
import { useSessionScope } from "@/shared/lib/session";
import { usePortfolios } from "@/shared/lib/usePortfolios";
import { HoverDetails } from "@/shared/ui/HoverDetails";
import { QueryRecovery } from "@/shared/ui/QueryRecovery";
import { SegmentedControl } from "@/shared/ui/SegmentedControl";
import { useQueryClient } from "@tanstack/react-query";
import { Info } from "lucide-react";
import { useState } from "react";
import { useParams, useSearchParams } from "react-router";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

type ConfigTab = "thresholds" | "channels";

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
      <div className={styles.tabRow}>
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
        <HoverDetails
          name={tab === "thresholds" ? "About portfolio thresholds" : "About user alert channels"}
          className={styles.helpTrigger}
          panelClassName={styles.helpPanel}
          label={<Info size={iconSize.sm} aria-hidden="true" />}
        >
          {tab === "thresholds" ? (
            <p className={styles.helpText}>
              Thresholds are per portfolio. These thresholds apply only to{" "}
              <strong>{portfolioName ?? "this portfolio"}</strong>. Changes apply on next Overview
              read or alert.
            </p>
          ) : (
            <p className={styles.helpText}>
              Alert channels are per user. These alert channels apply to every portfolio you own.
              Changes apply on next Overview read or alert.
            </p>
          )}
        </HoverDetails>
      </div>

      <div role="tabpanel" aria-label="Portfolio thresholds" hidden={tab !== "thresholds"}>
        <QueryRecovery
          query={thresholdsQuery}
          fallback="Portfolio thresholds could not be loaded."
        />
        {thresholdsQuery.data ? (
          <PortfolioThresholdsForm
            portfolioId={portfolioId}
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
