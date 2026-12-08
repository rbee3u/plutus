import { useEffect, useId, useRef, useState } from "react";
import { Pencil } from "lucide-react";
import { problemMessage } from "@/api";
import { formatPrice } from "@/shared/lib/amount";
import { iconSize } from "@/shared/icons/iconSizes";
import { parseAverageCostInput } from "../lib/averageCost";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

/**
 * The editable Average cost cell. Editing is owned by the table so only one
 * cell is open at a time; this component owns the draft, the inline error, and
 * the in-flight state. Enter or blur saves, Escape cancels, and an unchanged
 * value closes without a request.
 */
export function AverageCostCell({
  symbol,
  value,
  editing,
  onEdit,
  onCloseEdit,
  onSave,
}: {
  symbol: string;
  value: string | null;
  editing: boolean;
  onEdit: () => void;
  onCloseEdit: () => void;
  onSave: (symbol: string, value: string | null) => Promise<void>;
}) {
  const [draft, setDraft] = useState(value ?? "");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const errorId = useId();

  // The draft is seeded when the edit starts, so the effect only moves focus.
  useEffect(() => {
    if (!editing) return;
    const node = inputRef.current;
    node?.focus();
    node?.select();
  }, [editing]);

  function start() {
    setDraft(value ?? "");
    setError(null);
    onEdit();
  }

  async function commit() {
    if (savingRef.current) return;
    const checked = parseAverageCostInput(draft);
    if (checked.error) {
      setError(checked.error);
      return;
    }
    if (checked.value === (value ?? null)) {
      onCloseEdit();
      return;
    }
    savingRef.current = true;
    setSaving(true);
    setError(null);
    try {
      await onSave(symbol, checked.value);
      onCloseEdit();
    } catch (cause) {
      setError(problemMessage(cause, "Average cost could not be saved."));
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  }

  if (saving) {
    return (
      <span className={styles.averageCostSaving} role="status">
        Saving…
      </span>
    );
  }

  if (editing) {
    return (
      <span className={styles.averageCostEditor}>
        <input
          ref={inputRef}
          className={styles.averageCostInput}
          type="text"
          inputMode="decimal"
          autoComplete="off"
          spellCheck={false}
          aria-label={`Average cost for ${symbol} in USD`}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? errorId : undefined}
          value={draft}
          onChange={(event) => {
            setDraft(event.target.value);
            if (error) setError(null);
          }}
          onBlur={() => void commit()}
          onKeyDown={(event) => {
            if (event.key === "Enter") {
              event.preventDefault();
              void commit();
            } else if (event.key === "Escape") {
              event.preventDefault();
              setError(null);
              onCloseEdit();
            }
          }}
        />
        {error ? (
          <span id={errorId} className={styles.averageCostError} role="alert">
            {error}
          </span>
        ) : null}
      </span>
    );
  }

  return (
    <button
      type="button"
      className={`${styles.averageCostTrigger}${value ? "" : ` ${styles.averageCostTriggerEmpty}`}`}
      aria-label={
        value
          ? `Average cost for ${symbol}, ${formatPrice(value)} USD. Edit.`
          : `Set average cost for ${symbol}.`
      }
      onClick={start}
    >
      <span className={value ? undefined : shared.muted}>{value ? formatPrice(value) : "—"}</span>
      <Pencil className={styles.averageCostPencil} size={iconSize.xs} aria-hidden="true" />
    </button>
  );
}
