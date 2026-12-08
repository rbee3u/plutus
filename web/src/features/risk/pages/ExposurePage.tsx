import { useCallback, useId, useState } from "react";
import { Link, useParams } from "react-router";
import { useQueryClient } from "@tanstack/react-query";
import { AlertTriangle } from "lucide-react";
import { keys, listExposure, problemError, putExposureAverageCost } from "@/api";
import type { ExposureCoverage, ExposureList } from "@/api";
import { usePortfolioQuery } from "@/shared/lib/usePortfolioQuery";
import { useSessionScope } from "@/shared/lib/session";
import { useAuthenticatedWrite } from "@/shared/lib/useAuthenticatedWrite";
import { TableEmptyState } from "@/shared/ui/TableEmptyState";
import { IssuesPanel } from "@/shared/ui/IssueList";
import { iconSize } from "@/shared/icons/iconSizes";
import { ExposureSummaryBar } from "../components/ExposureSummaryBar";
import { ExposureTable } from "../components/ExposureTable";
import {
  HoldingsListRecovery,
  HoldingsNoPoint,
  useHoldingsFilters,
} from "@/features/holdings/filters";
import { TableFilterFooter } from "@/shared/ui/TableFilterFooter";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

function CoverageNotice({ coverage }: { coverage: ExposureCoverage }) {
  const parts: string[] = [];
  if (coverage.missingAccountCount > 0) {
    parts.push(
      `${coverage.missingAccountCount} account${coverage.missingAccountCount === 1 ? "" : "s"} missing`,
    );
  }
  if (coverage.staleAccountCount > 0) {
    parts.push(
      `${coverage.staleAccountCount} stale account${coverage.staleAccountCount === 1 ? "" : "s"}`,
    );
  }
  if (coverage.excludedAssetCount > 0) {
    parts.push(
      `${coverage.excludedAssetCount} excluded asset${coverage.excludedAssetCount === 1 ? "" : "s"} omitted`,
    );
  }
  if (coverage.unattributedPositionCount > 0) {
    parts.push(
      `${coverage.unattributedPositionCount} unattributed position${coverage.unattributedPositionCount === 1 ? "" : "s"}`,
    );
  }
  if (parts.length === 0) return null;
  const omits = coverage.missingAccountCount > 0 || coverage.unattributedPositionCount > 0;
  const hasIssues =
    coverage.missingAccountCount > 0 ||
    coverage.staleAccountCount > 0 ||
    coverage.unattributedPositionCount > 0;
  return (
    <div className={`${shared.notice} ${styles.exposureNotice}`} role="status">
      <AlertTriangle size={iconSize.sm} aria-hidden="true" />
      <span>{parts.join(" · ")}</span>
      {omits ? <span className={shared.muted}>Known totals may omit their holdings.</span> : null}
      {hasIssues ? <a href="#exposure-issues">View issues</a> : null}
    </div>
  );
}

export function ExposurePage() {
  const { portfolioId = "" } = useParams();
  const { userId } = useSessionScope();
  const queryClient = useQueryClient();
  const write = useAuthenticatedWrite();
  const filters = useHoldingsFilters(portfolioId);
  const { platform, identityId, symbol } = filters.values;
  const offset = filters.offset;
  const query = usePortfolioQuery<ExposureList>({
    key: (userId, portfolioId) =>
      keys.exposure(userId, portfolioId, platform, identityId, symbol, offset, filters.readId),
    ready: filters.ready,
    load: (portfolioId) =>
      filters.read((cycleId) =>
        listExposure({
          path: { portfolioId },
          query: {
            platform: platform || undefined,
            identityId: identityId || undefined,
            q: symbol || undefined,
            offset,
            limit: 50,
            cycleId,
          },
        }),
      ),
  });
  const data = query.data;
  const detailId = useId();
  const saveAverageCost = useCallback(
    async (symbol: string, value: string | null) => {
      const result = await write(() =>
        putExposureAverageCost({
          path: { portfolioId, canonicalAssetSymbol: symbol },
          body: { averageCostUsd: value },
        }),
      );
      if (result.error) {
        throw problemError(result.error, "Average cost could not be saved.");
      }
      await queryClient.invalidateQueries({ queryKey: keys.exposure(userId, portfolioId) });
    },
    [portfolioId, queryClient, userId, write],
  );
  const scope = [platform, identityId, symbol, offset, data?.context.cycleId ?? ""].join("\u0000");
  const [openState, setOpenState] = useState<{ scope: string; key: string | null }>({
    scope: "",
    key: null,
  });
  const open = openState.scope === scope ? openState.key : null;
  const toggle = (key: string) => {
    setOpenState({ scope, key: open === key ? null : key });
  };

  const empty = query.isPending ? (
    <TableEmptyState title="Loading exposure..." />
  ) : query.isError && !data ? (
    <TableEmptyState
      title="Exposure could not be loaded"
      help="Check the notice above to retry the request."
    />
  ) : !data?.context.cycleId ? (
    <HoldingsNoPoint filters={filters} />
  ) : !data.coverage.complete && data.items.length === 0 ? (
    <TableEmptyState
      title="Exposure data is incomplete"
      help="Some accounts have no compatible successful report."
    />
  ) : filters.hasFilters ? (
    <TableEmptyState
      title="No exposure matches these filters"
      help="Try adjusting the platform, identity, or asset filter."
    />
  ) : (
    <TableEmptyState
      title="No exposure to display"
      help="Balances and open positions across selected accounts appear here."
      action={<Link to={`/p/${portfolioId}/holdings/balances`}>View balances</Link>}
    />
  );

  const rows = data?.items ?? [];
  return (
    <section className={shared.wide}>
      <HoldingsListRecovery
        query={query}
        filters={filters}
        fallback="Exposure could not be loaded."
      />
      {data?.context.cycleId ? (
        <ExposureSummaryBar
          context={data.context}
          summary={data.summary}
          coverage={data.coverage}
          filtered={filters.hasFilters}
        />
      ) : null}
      {data ? <CoverageNotice coverage={data.coverage} /> : null}
      <ExposureTable
        rows={rows}
        platforms={filters.platforms.data?.items}
        filters={filters}
        timezone={data?.context.timezone}
        cycleId={data?.context.cycleId ?? ""}
        platform={platform || undefined}
        identityId={identityId || undefined}
        openKey={open}
        detailId={detailId}
        onToggle={toggle}
        onSaveAverageCost={saveAverageCost}
        busy={query.isFetching}
        empty={empty}
      />
      <TableFilterFooter
        page={data?.page}
        onPageChange={filters.page}
        hasFilters={filters.hasFilters}
        onReset={filters.reset}
      >
        <span className={shared.muted}>assets · sorted by reference value</span>
      </TableFilterFooter>
      {data?.context.cycleId ? (
        <div id="exposure-issues">
          <IssuesPanel
            issues={data.issues}
            timezone={data.context.timezone}
            resolveScope={filters.resolveIssueScope}
          />
        </div>
      ) : null}
    </section>
  );
}
