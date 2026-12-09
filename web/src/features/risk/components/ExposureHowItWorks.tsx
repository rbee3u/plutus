import { Dialog } from "@/shared/ui/Dialog";
import shared from "@/shared/styles/page.module.css";

export function ExposureHowItWorks({
  open,
  onClose,
  stablecoinSymbols,
}: {
  open: boolean;
  onClose: () => void;
  stablecoinSymbols: string[];
}) {
  const classified = stablecoinSymbols.length > 0 ? stablecoinSymbols.join(", ") : "none";
  return (
    <Dialog open={open} title="How portfolio exposure works" onClose={onClose}>
      <p>
        Portfolio exposure is the signed coin quantity left after netting each selected account's
        balance equity against its open linear and inverse contracts, then summing every account and
        platform by canonical asset. Long is positive; short is negative.
      </p>
      <p>
        <strong>The three USD amounts are a gross display composition.</strong> Each row's net
        quantity is multiplied by its reference price, the absolute value is taken, and those
        absolute values are summed into stablecoins, non-stablecoins, and total. Row values never
        offset across assets. The table still shows signed row values, so{" "}
        <strong>Total equals the sum of the absolute Value (USD) column, not its signed sum</strong>
        {"."} The amounts are not a valuation, net worth, hedge, or liquidation measure.
      </p>
      <p>
        Stablecoins are USD-pegged canonical assets in the maintained set. This view classifies:{" "}
        {classified}. USD, USDT, and USDC value at one USD; other stablecoins use their reference
        price.
      </p>
      <p>
        A row without a USD value is left out of the amounts and named in the summary note. A class
        with no known value shows —, never $0; a known zero shows $0. Missing accounts and excluded
        assets are named in the coverage notice.
      </p>
      <p>
        Funding, earn, dual investment, and loan balances are already in balances and are counted
        once. Manual balances are included; pending manual edits and excluded assets are not.
      </p>
      <p>
        A partial row sums the accounts it knows and names the rest. An unknown row is shown as —,
        never zero. A stale report is carried forward and marked.
      </p>
      <p>
        Rows are net across accounts before the absolute value, so a long and a short quantity of
        the same canonical asset on different accounts still offset. Cross-platform netting is not a
        liquidation, margin, or hedge measure. Value (USD) uses one reference price from the largest
        absolute known contribution; it is a display reference, not a valuation. Options are not
        collected, and Binance portfolio margin may omit them.
      </p>
      <p className={shared.muted}>
        Pending manual edits take effect at the next collection cycle. Excluded assets keep their
        catalog exclusion and are omitted from this view.
      </p>
    </Dialog>
  );
}
