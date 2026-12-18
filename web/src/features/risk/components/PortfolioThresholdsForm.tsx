import { problemMessage, putPortfolioRiskThresholds, type RiskThresholds } from "@/api";
import {
  invertedThresholdOrderError,
  leverageThresholdError,
  rateThresholdError,
  thresholdOrderError,
  type RiskField,
  type RiskFieldErrors,
} from "@/features/risk/lib/riskForm";
import { iconSize } from "@/shared/icons/iconSizes";
import { useAuthenticatedWrite } from "@/shared/lib/useAuthenticatedWrite";
import { ActionButton } from "@/shared/ui/ActionButton";
import { Badge } from "@/shared/ui/Badge";
import { TextInput } from "@/shared/ui/FormControls";
import { TriangleAlert } from "lucide-react";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

const CONFLICT = "These thresholds changed elsewhere. Reload the latest values before saving.";
const SAVED_JUST_NOW = "Saved just now";
const SAVED = "Saved";

const FIELD_ORDER: readonly RiskField[] = [
  "leverageMedium",
  "leverageHigh",
  "mmrMedium",
  "mmrHigh",
  "distanceMedium",
  "distanceHigh",
  "ltvMedium",
  "ltvHigh",
];

export function PortfolioThresholdsForm({
  portfolioId,
  portfolioName,
  initial,
  onSaved,
  onReload,
  onDirtyChange,
}: {
  portfolioId: string;
  portfolioName?: string;
  initial: RiskThresholds;
  onSaved: (next: RiskThresholds) => void;
  onReload: () => Promise<RiskThresholds>;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const write = useAuthenticatedWrite();
  const [baseline, setBaseline] = useState(initial);
  const [leverageMedium, setLeverageMedium] = useState(
    initial.metrics.realLeverage.mediumThreshold,
  );
  const [leverageHigh, setLeverageHigh] = useState(initial.metrics.realLeverage.highThreshold);
  const [mmrMedium, setMmrMedium] = useState(
    initial.metrics.maintenanceMarginRatio.mediumThreshold,
  );
  const [mmrHigh, setMmrHigh] = useState(initial.metrics.maintenanceMarginRatio.highThreshold);
  const [distanceMedium, setDistanceMedium] = useState(
    initial.metrics.liquidationDistance.mediumThreshold,
  );
  const [distanceHigh, setDistanceHigh] = useState(
    initial.metrics.liquidationDistance.highThreshold,
  );
  const [ltvMedium, setLtvMedium] = useState(initial.metrics.loanLtv.mediumThreshold);
  const [ltvHigh, setLtvHigh] = useState(initial.metrics.loanLtv.highThreshold);
  const [fieldErrors, setFieldErrors] = useState<RiskFieldErrors>({});
  const [saveError, setSaveError] = useState<string | null>(null);
  const [needsReload, setNeedsReload] = useState(false);
  const [busy, setBusy] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const statusTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const leverageLabelId = useId();
  const mmrLabelId = useId();
  const distanceLabelId = useId();
  const ltvLabelId = useId();
  const leverageMediumRef = useRef<HTMLInputElement>(null);
  const leverageHighRef = useRef<HTMLInputElement>(null);
  const mmrMediumRef = useRef<HTMLInputElement>(null);
  const mmrHighRef = useRef<HTMLInputElement>(null);
  const distanceMediumRef = useRef<HTMLInputElement>(null);
  const distanceHighRef = useRef<HTMLInputElement>(null);
  const ltvMediumRef = useRef<HTMLInputElement>(null);
  const ltvHighRef = useRef<HTMLInputElement>(null);

  const dirty =
    leverageMedium.trim() !== baseline.metrics.realLeverage.mediumThreshold ||
    leverageHigh.trim() !== baseline.metrics.realLeverage.highThreshold ||
    mmrMedium.trim() !== baseline.metrics.maintenanceMarginRatio.mediumThreshold ||
    mmrHigh.trim() !== baseline.metrics.maintenanceMarginRatio.highThreshold ||
    distanceMedium.trim() !== baseline.metrics.liquidationDistance.mediumThreshold ||
    distanceHigh.trim() !== baseline.metrics.liquidationDistance.highThreshold ||
    ltvMedium.trim() !== baseline.metrics.loanLtv.mediumThreshold ||
    ltvHigh.trim() !== baseline.metrics.loanLtv.highThreshold;

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  useEffect(() => {
    return () => {
      if (statusTimer.current) clearTimeout(statusTimer.current);
    };
  }, []);

  function focusField(field: RiskField) {
    switch (field) {
      case "leverageMedium":
        leverageMediumRef.current?.focus();
        break;
      case "leverageHigh":
        leverageHighRef.current?.focus();
        break;
      case "mmrMedium":
        mmrMediumRef.current?.focus();
        break;
      case "mmrHigh":
        mmrHighRef.current?.focus();
        break;
      case "distanceMedium":
        distanceMediumRef.current?.focus();
        break;
      case "distanceHigh":
        distanceHighRef.current?.focus();
        break;
      case "ltvMedium":
        ltvMediumRef.current?.focus();
        break;
      case "ltvHigh":
        ltvHighRef.current?.focus();
        break;
    }
  }

  function clearFieldError(field: RiskField) {
    setFieldErrors((current) => {
      if (!current[field]) return current;
      const next = { ...current };
      delete next[field];
      return next;
    });
  }

  function edited() {
    if (status) setStatus(null);
    if (saveError && !needsReload) setSaveError(null);
  }

  function collectedErrors(): RiskFieldErrors {
    const errors: RiskFieldErrors = {};
    const leverageMediumMessage = leverageThresholdError(leverageMedium);
    if (leverageMediumMessage) errors.leverageMedium = leverageMediumMessage;
    const leverageHighMessage = leverageThresholdError(leverageHigh);
    if (leverageHighMessage) errors.leverageHigh = leverageHighMessage;
    if (!leverageMediumMessage && !leverageHighMessage) {
      const order = thresholdOrderError(leverageMedium, leverageHigh);
      if (order) errors.leverageMedium = order;
    }
    const mmrMediumMessage = rateThresholdError(mmrMedium);
    if (mmrMediumMessage) errors.mmrMedium = mmrMediumMessage;
    const mmrHighMessage = rateThresholdError(mmrHigh);
    if (mmrHighMessage) errors.mmrHigh = mmrHighMessage;
    if (!mmrMediumMessage && !mmrHighMessage) {
      const order = thresholdOrderError(mmrMedium, mmrHigh);
      if (order) errors.mmrMedium = order;
    }
    const distanceMediumMessage = rateThresholdError(distanceMedium);
    if (distanceMediumMessage) errors.distanceMedium = distanceMediumMessage;
    const distanceHighMessage = rateThresholdError(distanceHigh);
    if (distanceHighMessage) errors.distanceHigh = distanceHighMessage;
    if (!distanceMediumMessage && !distanceHighMessage) {
      const order = invertedThresholdOrderError(distanceMedium, distanceHigh);
      if (order) errors.distanceMedium = order;
    }
    const ltvMediumMessage = rateThresholdError(ltvMedium);
    if (ltvMediumMessage) errors.ltvMedium = ltvMediumMessage;
    const ltvHighMessage = rateThresholdError(ltvHigh);
    if (ltvHighMessage) errors.ltvHigh = ltvHighMessage;
    if (!ltvMediumMessage && !ltvHighMessage) {
      const order = thresholdOrderError(ltvMedium, ltvHigh);
      if (order) errors.ltvMedium = order;
    }
    return errors;
  }

  function focusFirstInvalid(errors: RiskFieldErrors) {
    const first = FIELD_ORDER.find((field) => errors[field]);
    if (first) focusField(first);
  }

  function noteSaved() {
    setStatus(SAVED_JUST_NOW);
    if (statusTimer.current) clearTimeout(statusTimer.current);
    statusTimer.current = setTimeout(() => setStatus(SAVED), 60_000);
  }

  function accept(next: RiskThresholds, justSaved: boolean) {
    if (statusTimer.current) {
      clearTimeout(statusTimer.current);
      statusTimer.current = null;
    }
    setBaseline(next);
    setLeverageMedium(next.metrics.realLeverage.mediumThreshold);
    setLeverageHigh(next.metrics.realLeverage.highThreshold);
    setMmrMedium(next.metrics.maintenanceMarginRatio.mediumThreshold);
    setMmrHigh(next.metrics.maintenanceMarginRatio.highThreshold);
    setDistanceMedium(next.metrics.liquidationDistance.mediumThreshold);
    setDistanceHigh(next.metrics.liquidationDistance.highThreshold);
    setLtvMedium(next.metrics.loanLtv.mediumThreshold);
    setLtvHigh(next.metrics.loanLtv.highThreshold);
    setFieldErrors({});
    setSaveError(null);
    setNeedsReload(false);
    if (next.version === 0) setStatus(null);
    else if (justSaved) noteSaved();
    else setStatus(SAVED);
  }

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (busy || reloading || needsReload) return;
    const errors = collectedErrors();
    if (Object.keys(errors).length > 0) {
      setFieldErrors(errors);
      focusFirstInvalid(errors);
      return;
    }
    setSaveError(null);
    setStatus(null);
    setBusy(true);
    try {
      const result = await write(() =>
        putPortfolioRiskThresholds({
          path: { portfolioId },
          headers: { "If-Edit-Version": String(baseline.version) },
          body: {
            metrics: {
              realLeverage: {
                mediumThreshold: leverageMedium.trim(),
                highThreshold: leverageHigh.trim(),
              },
              maintenanceMarginRatio: {
                mediumThreshold: mmrMedium.trim(),
                highThreshold: mmrHigh.trim(),
              },
              liquidationDistance: {
                mediumThreshold: distanceMedium.trim(),
                highThreshold: distanceHigh.trim(),
              },
              loanLtv: {
                mediumThreshold: ltvMedium.trim(),
                highThreshold: ltvHigh.trim(),
              },
            },
          },
        }),
      );
      if (result.response?.status === 412) {
        setNeedsReload(true);
        setSaveError(CONFLICT);
        return;
      }
      if (result.error || !result.data) {
        setSaveError(problemMessage(result.error, "The portfolio thresholds could not be saved."));
        return;
      }
      accept(result.data, true);
      onSaved(result.data);
    } catch (cause) {
      setSaveError(
        problemMessage(
          cause,
          "The portfolio thresholds could not be saved. Check the network and retry.",
        ),
      );
    } finally {
      setBusy(false);
    }
  }

  async function reloadLatest() {
    if (busy || reloading) return;
    setReloading(true);
    setSaveError(null);
    try {
      const latest = await onReload();
      accept(latest, false);
    } catch (cause) {
      setSaveError(problemMessage(cause, "The portfolio thresholds could not be loaded."));
    } finally {
      setReloading(false);
    }
  }

  const leverageHintId = `${leverageLabelId}-hint`;
  const leverageDirId = `${leverageLabelId}-direction`;
  const mmrHintId = `${mmrLabelId}-hint`;
  const mmrDirId = `${mmrLabelId}-direction`;
  const distanceHintId = `${distanceLabelId}-hint`;
  const distanceDirId = `${distanceLabelId}-direction`;
  const ltvHintId = `${ltvLabelId}-hint`;
  const ltvDirId = `${ltvLabelId}-direction`;
  const leverageMediumDescribedBy = `${leverageDirId} ${leverageHintId}${
    fieldErrors.leverageMedium ? ` ${leverageLabelId}-error` : ""
  }`;
  const leverageHighDescribedBy = `${leverageDirId} ${leverageHintId}${
    fieldErrors.leverageHigh ? ` ${leverageLabelId}-high-error` : ""
  }`;
  const mmrMediumDescribedBy = `${mmrDirId} ${mmrHintId}${
    fieldErrors.mmrMedium ? ` ${mmrLabelId}-error` : ""
  }`;
  const mmrHighDescribedBy = `${mmrDirId} ${mmrHintId}${
    fieldErrors.mmrHigh ? ` ${mmrLabelId}-high-error` : ""
  }`;
  const distanceMediumDescribedBy = `${distanceDirId} ${distanceHintId}${
    fieldErrors.distanceMedium ? ` ${distanceLabelId}-error` : ""
  }`;
  const distanceHighDescribedBy = `${distanceDirId} ${distanceHintId}${
    fieldErrors.distanceHigh ? ` ${distanceLabelId}-high-error` : ""
  }`;
  const ltvMediumDescribedBy = `${ltvDirId} ${ltvHintId}${
    fieldErrors.ltvMedium ? ` ${ltvLabelId}-error` : ""
  }`;
  const ltvHighDescribedBy = `${ltvDirId} ${ltvHintId}${
    fieldErrors.ltvHigh ? ` ${ltvLabelId}-high-error` : ""
  }`;

  return (
    <form className={shared.form} onSubmit={(event) => void onSubmit(event)} noValidate>
      <section className={styles.card}>
        <div className={styles.cardHead}>
          <h2>Portfolio thresholds</h2>
        </div>

        <p className={shared.notice}>
          These thresholds apply only to <strong>{portfolioName ?? "this portfolio"}</strong>.
        </p>

        <div className={styles.metricTable}>
          <div className={styles.metricHead} aria-hidden="true">
            <span />
            <span>Medium threshold</span>
            <span>High threshold</span>
          </div>
          <div className={styles.metricRow}>
            <div className={styles.metricDesc}>
              <span id={leverageLabelId} className={styles.metricName}>
                Real leverage
              </span>
              <span id={leverageDirId} className={styles.metricDir}>
                At or above
              </span>
              <p id={leverageHintId} className={styles.metricHint}>
                Absolute position notional ÷ adjusted equity. Accepts 0.1 to 100 with up to 2
                decimals.
              </p>
            </div>
            <div className={styles.thresholdCell}>
              <span className={styles.mobileLabel} aria-hidden="true">
                Medium risk
              </span>
              <div className={styles.inputWithUnit}>
                <TextInput
                  ref={leverageMediumRef}
                  inputMode="decimal"
                  autoComplete="off"
                  value={leverageMedium}
                  disabled={busy}
                  aria-label="Real leverage medium threshold"
                  aria-invalid={Boolean(fieldErrors.leverageMedium)}
                  aria-describedby={leverageMediumDescribedBy}
                  onChange={(event) => {
                    setLeverageMedium(event.target.value);
                    clearFieldError("leverageMedium");
                    edited();
                  }}
                  onBlur={() =>
                    setFieldErrors((current) => ({
                      ...current,
                      leverageMedium: leverageThresholdError(leverageMedium) ?? undefined,
                    }))
                  }
                />
                <span className={styles.unit} aria-hidden="true">
                  x
                </span>
              </div>
              {fieldErrors.leverageMedium ? (
                <p id={`${leverageLabelId}-error`} className={styles.fieldError} role="alert">
                  {fieldErrors.leverageMedium}
                </p>
              ) : null}
            </div>
            <div className={styles.thresholdCell}>
              <span className={styles.mobileLabel} aria-hidden="true">
                High risk
              </span>
              <div className={styles.inputWithUnit}>
                <TextInput
                  ref={leverageHighRef}
                  inputMode="decimal"
                  autoComplete="off"
                  value={leverageHigh}
                  disabled={busy}
                  aria-label="Real leverage high threshold"
                  aria-invalid={Boolean(fieldErrors.leverageHigh)}
                  aria-describedby={leverageHighDescribedBy}
                  onChange={(event) => {
                    setLeverageHigh(event.target.value);
                    clearFieldError("leverageHigh");
                    edited();
                  }}
                  onBlur={() =>
                    setFieldErrors((current) => ({
                      ...current,
                      leverageHigh: leverageThresholdError(leverageHigh) ?? undefined,
                    }))
                  }
                />
                <span className={styles.unit} aria-hidden="true">
                  x
                </span>
              </div>
              {fieldErrors.leverageHigh ? (
                <p id={`${leverageLabelId}-high-error`} className={styles.fieldError} role="alert">
                  {fieldErrors.leverageHigh}
                </p>
              ) : null}
            </div>
          </div>
          <div className={styles.metricRow}>
            <div className={styles.metricDesc}>
              <span id={mmrLabelId} className={styles.metricName}>
                Maintenance margin ratio (MMR)
              </span>
              <span id={mmrDirId} className={styles.metricDir}>
                At or above
              </span>
              <p id={mmrHintId} className={styles.metricHint}>
                Maintenance margin ÷ adjusted equity. Accepts 0.0001 to 10 with up to 4 decimals.
              </p>
            </div>
            <div className={styles.thresholdCell}>
              <span className={styles.mobileLabel} aria-hidden="true">
                Medium risk
              </span>
              <TextInput
                ref={mmrMediumRef}
                inputMode="decimal"
                autoComplete="off"
                value={mmrMedium}
                disabled={busy}
                aria-label="Maintenance margin ratio medium threshold"
                aria-invalid={Boolean(fieldErrors.mmrMedium)}
                aria-describedby={mmrMediumDescribedBy}
                onChange={(event) => {
                  setMmrMedium(event.target.value);
                  clearFieldError("mmrMedium");
                  edited();
                }}
                onBlur={() =>
                  setFieldErrors((current) => ({
                    ...current,
                    mmrMedium: rateThresholdError(mmrMedium) ?? undefined,
                  }))
                }
              />
              {fieldErrors.mmrMedium ? (
                <p id={`${mmrLabelId}-error`} className={styles.fieldError} role="alert">
                  {fieldErrors.mmrMedium}
                </p>
              ) : null}
            </div>
            <div className={styles.thresholdCell}>
              <span className={styles.mobileLabel} aria-hidden="true">
                High risk
              </span>
              <TextInput
                ref={mmrHighRef}
                inputMode="decimal"
                autoComplete="off"
                value={mmrHigh}
                disabled={busy}
                aria-label="Maintenance margin ratio high threshold"
                aria-invalid={Boolean(fieldErrors.mmrHigh)}
                aria-describedby={mmrHighDescribedBy}
                onChange={(event) => {
                  setMmrHigh(event.target.value);
                  clearFieldError("mmrHigh");
                  edited();
                }}
                onBlur={() =>
                  setFieldErrors((current) => ({
                    ...current,
                    mmrHigh: rateThresholdError(mmrHigh) ?? undefined,
                  }))
                }
              />
              {fieldErrors.mmrHigh ? (
                <p id={`${mmrLabelId}-high-error`} className={styles.fieldError} role="alert">
                  {fieldErrors.mmrHigh}
                </p>
              ) : null}
            </div>
          </div>
          <div className={styles.metricRow}>
            <div className={styles.metricDesc}>
              <span id={distanceLabelId} className={styles.metricName}>
                Liquidation distance
              </span>
              <span id={distanceDirId} className={styles.metricDir}>
                At or below
              </span>
              <p id={distanceHintId} className={styles.metricHint}>
                Mark to reported liquidation price gap ÷ Mark. Accepts 0.0001 to 10 with up to 4
                decimals. 0.5 = 50%.
              </p>
            </div>
            <div className={styles.thresholdCell}>
              <span className={styles.mobileLabel} aria-hidden="true">
                Medium risk
              </span>
              <TextInput
                ref={distanceMediumRef}
                inputMode="decimal"
                autoComplete="off"
                value={distanceMedium}
                disabled={busy}
                aria-label="Liquidation distance medium threshold"
                aria-invalid={Boolean(fieldErrors.distanceMedium)}
                aria-describedby={distanceMediumDescribedBy}
                onChange={(event) => {
                  setDistanceMedium(event.target.value);
                  clearFieldError("distanceMedium");
                  edited();
                }}
                onBlur={() =>
                  setFieldErrors((current) => ({
                    ...current,
                    distanceMedium: rateThresholdError(distanceMedium) ?? undefined,
                  }))
                }
              />
              {fieldErrors.distanceMedium ? (
                <p id={`${distanceLabelId}-error`} className={styles.fieldError} role="alert">
                  {fieldErrors.distanceMedium}
                </p>
              ) : null}
            </div>
            <div className={styles.thresholdCell}>
              <span className={styles.mobileLabel} aria-hidden="true">
                High risk
              </span>
              <TextInput
                ref={distanceHighRef}
                inputMode="decimal"
                autoComplete="off"
                value={distanceHigh}
                disabled={busy}
                aria-label="Liquidation distance high threshold"
                aria-invalid={Boolean(fieldErrors.distanceHigh)}
                aria-describedby={distanceHighDescribedBy}
                onChange={(event) => {
                  setDistanceHigh(event.target.value);
                  clearFieldError("distanceHigh");
                  edited();
                }}
                onBlur={() =>
                  setFieldErrors((current) => ({
                    ...current,
                    distanceHigh: rateThresholdError(distanceHigh) ?? undefined,
                  }))
                }
              />
              {fieldErrors.distanceHigh ? (
                <p id={`${distanceLabelId}-high-error`} className={styles.fieldError} role="alert">
                  {fieldErrors.distanceHigh}
                </p>
              ) : null}
            </div>
          </div>
          <div className={styles.metricRow}>
            <div className={styles.metricDesc}>
              <span id={ltvLabelId} className={styles.metricName}>
                Loan LTV
              </span>
              <span id={ltvDirId} className={styles.metricDir}>
                At or above
              </span>
              <p id={ltvHintId} className={styles.metricHint}>
                Platform-reported current LTV. Accepts 0.0001 to 10 with up to 4 decimals. 0.7 =
                70%.
              </p>
            </div>
            <div className={styles.thresholdCell}>
              <span className={styles.mobileLabel} aria-hidden="true">
                Medium risk
              </span>
              <TextInput
                ref={ltvMediumRef}
                inputMode="decimal"
                autoComplete="off"
                value={ltvMedium}
                disabled={busy}
                aria-label="Loan LTV medium threshold"
                aria-invalid={Boolean(fieldErrors.ltvMedium)}
                aria-describedby={ltvMediumDescribedBy}
                onChange={(event) => {
                  setLtvMedium(event.target.value);
                  clearFieldError("ltvMedium");
                  edited();
                }}
                onBlur={() =>
                  setFieldErrors((current) => ({
                    ...current,
                    ltvMedium: rateThresholdError(ltvMedium) ?? undefined,
                  }))
                }
              />
              {fieldErrors.ltvMedium ? (
                <p id={`${ltvLabelId}-error`} className={styles.fieldError} role="alert">
                  {fieldErrors.ltvMedium}
                </p>
              ) : null}
            </div>
            <div className={styles.thresholdCell}>
              <span className={styles.mobileLabel} aria-hidden="true">
                High risk
              </span>
              <TextInput
                ref={ltvHighRef}
                inputMode="decimal"
                autoComplete="off"
                value={ltvHigh}
                disabled={busy}
                aria-label="Loan LTV high threshold"
                aria-invalid={Boolean(fieldErrors.ltvHigh)}
                aria-describedby={ltvHighDescribedBy}
                onChange={(event) => {
                  setLtvHigh(event.target.value);
                  clearFieldError("ltvHigh");
                  edited();
                }}
                onBlur={() =>
                  setFieldErrors((current) => ({
                    ...current,
                    ltvHigh: rateThresholdError(ltvHigh) ?? undefined,
                  }))
                }
              />
              {fieldErrors.ltvHigh ? (
                <p id={`${ltvLabelId}-high-error`} className={styles.fieldError} role="alert">
                  {fieldErrors.ltvHigh}
                </p>
              ) : null}
            </div>
          </div>
        </div>

        <div className={styles.levelLegend} aria-label="Risk levels">
          <div className={styles.levelRow}>
            <Badge>NORMAL</Badge>
            <span>No metric reaches a threshold. No alert.</span>
          </div>
          <div className={styles.levelRow}>
            <Badge tone="warn">MEDIUM</Badge>
            <span>
              A metric reaches its medium threshold. Sends a <strong>WARNING</strong> to the warning
              channel.
            </span>
          </div>
          <div className={styles.levelRow}>
            <Badge tone="bad">HIGH</Badge>
            <span>
              A metric reaches its high threshold. Sends a <strong>CRITICAL</strong> to the critical
              channel.
            </span>
          </div>
          <p className={styles.levelNote}>
            <TriangleAlert size={iconSize.xs} aria-hidden="true" />
            Negative adjusted equity is HIGH immediately. Zero equity is HIGH only when a known open
            position exists; a known empty account stays NORMAL while its MMR is below the medium
            threshold.
          </p>
        </div>

        <details className={styles.disclosure}>
          <summary>What is rated</summary>
          <p>
            Real leverage, MMR, and liquidation distance are rated for Binance portfolio margin,
            Binance classic USDⓈ-M futures, OKX trading, Bybit unified, and Kraken unified main or
            separate Multi-M. The distance uses the closest position whose report carries a positive
            liquidation price and Mark; positions without one do not rate it. Loan LTV is rated for
            selected Loans accounts on Binance Flexible Loan and OKX Flexible Loan and uses the
            highest LTV the platform reports across that account&apos;s loan positions. A loans
            account with a successful empty report is NORMAL. Binance classic COIN-M, spot
            cross-margin, and isolated-margin wallets expose no account-level maintenance margin and
            stay outside this rating. An account in these scopes with a report but no known metric
            is named in a notice above the tree and never sends an alert. A stale report still uses
            its last known values.
          </p>
        </details>
      </section>

      {saveError ? (
        <div className={shared.alert} role="alert">
          <p>{saveError}</p>
          {needsReload ? (
            <div className={shared.actions}>
              <ActionButton
                type="button"
                disabled={busy || reloading}
                onClick={() => void reloadLatest()}
              >
                Reload
              </ActionButton>
            </div>
          ) : null}
        </div>
      ) : null}

      <div className={shared.actions}>
        <ActionButton type="submit" tone="primary" disabled={busy || reloading || needsReload}>
          Save thresholds
        </ActionButton>
        {status && !dirty ? (
          <span className={shared.muted} role="status">
            {status}
          </span>
        ) : null}
      </div>
    </form>
  );
}
