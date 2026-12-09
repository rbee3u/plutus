import type { ReactNode } from "react";
import { useParams } from "react-router";
import { keys, listLoans } from "@/api";
import type { LoanPositionList } from "@/api";
import { usePortfolioQuery } from "@/shared/lib/usePortfolioQuery";
import { IssuesPanel } from "@/shared/ui/IssueList";
import { TableEmptyState } from "@/shared/ui/TableEmptyState";
import { LoanPositionsTable } from "../components/LoanPositionsTable";
import { LoansSummary } from "../components/LoansSummary";
import {
  HoldingsFilterFooter,
  HoldingsListRecovery,
  HoldingsNoPoint,
} from "../components/HoldingsFilterControls";
import { useHoldingsFilters } from "../hooks/useHoldingsFilters";
import { holdingsListRequest } from "../lib/listRequest";
import shared from "@/shared/styles/page.module.css";

export function LoansPage() {
  const { portfolioId = "" } = useParams();
  const filters = useHoldingsFilters(portfolioId);
  const { platform, identityId, symbol } = filters.values;
  const offset = filters.offset;
  const query = usePortfolioQuery<LoanPositionList>({
    key: (userId, portfolioId) =>
      keys.loans(userId, portfolioId, platform, identityId, symbol, offset, filters.readId),
    ready: filters.ready,
    load: (portfolioId) =>
      filters.read((cycleId) =>
        listLoans({
          path: { portfolioId },
          query: { ...holdingsListRequest(filters), cycleId },
        }),
      ),
  });
  const data = query.data;
  let empty: ReactNode | undefined;
  if (query.isError && !data) {
    empty = (
      <TableEmptyState
        title="Loan positions could not be loaded"
        help="Check the notice above to retry the request."
      />
    );
  } else if (!data?.context.cycleId) {
    empty = <HoldingsNoPoint filters={filters} />;
  } else if (!data.coverage.complete) {
    empty = (
      <TableEmptyState
        title="Loan data is incomplete"
        help="Some Loans accounts have no compatible successful report."
      />
    );
  } else if (filters.hasFilters) {
    empty = (
      <TableEmptyState
        title="No loan positions match these filters"
        help="Try adjusting your platform, identity, or asset filter."
      />
    );
  }
  return (
    <section className={shared.wide}>
      <HoldingsListRecovery
        query={query}
        filters={filters}
        fallback="Loan positions could not be loaded."
      />
      {data?.context.cycleId ? (
        <LoansSummary
          context={data.context}
          total={data.page.total}
          platforms={data.filteredPlatforms}
          completeness={data.filteredTotalCompleteness}
          freshness={data.filteredTotalFreshness}
        />
      ) : null}
      <LoanPositionsTable
        items={data?.items ?? []}
        timezone={data?.context.timezone}
        showAccount
        loading={query.isPending}
        filters={filters}
        empty={empty}
      />
      <HoldingsFilterFooter
        filters={filters}
        page={data && (data.coverage.complete || data.page.total > 0) ? data.page : undefined}
      />
      {data?.context.cycleId ? (
        <IssuesPanel
          issues={data.issues}
          timezone={data.context.timezone}
          resolveScope={filters.resolveIssueScope}
        />
      ) : null}
    </section>
  );
}
