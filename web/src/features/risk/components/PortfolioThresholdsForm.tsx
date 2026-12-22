import { problemMessage, putPortfolioRiskThresholds, type RiskThresholds } from "@/api";
import {
  invertedThresholdOrderError,
  leverageThresholdError,
  percentToRatio,
  rateThresholdError,
  ratioToPercent,
  thresholdOrderError,
  type RiskFieldErrors,
} from "@/features/risk/lib/riskForm";
import { useAuthenticatedWrite } from "@/shared/lib/useAuthenticatedWrite";
import { ActionButton } from "@/shared/ui/ActionButton";
import { Badge } from "@/shared/ui/Badge";
import { TextInput } from "@/shared/ui/FormControls";
import { HoverDetails } from "@/shared/ui/HoverDetails";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

const CONFLICT = "These thresholds changed elsewhere. Reload the latest values before saving.";
const SAVED_JUST_NOW = "Saved just now";
const SAVED = "Saved";

const LEVERAGE_HELP =
  "Absolute position notional ÷ adjusted equity. Enter 0.1 to 100, up to 2 decimals.";
const MMR_HELP = "Maintenance margin ÷ adjusted equity. Enter 0.01% to 1000%, up to 2 decimals.";
const DISTANCE_HELP =
  "Gap between Mark and the reported liquidation price, divided by Mark. Enter 0.01% to 1000%, up to 2 decimals.";
const LTV_HELP =
  "Highest current LTV the platform reports for the account. Enter 0.01% to 1000%, up to 2 decimals.";

type ThresholdField =
  | "leverageMedium"
  | "leverageHigh"
  | "mmrMedium"
  | "mmrHigh"
  | "distanceMedium"
  | "distanceHigh"
  | "ltvMedium"
  | "ltvHigh";

type ThresholdValues = Record<ThresholdField, string>;

type MetricConfig = {
  id: string;
  label: string;
  direction: string;
  help: string;
  unit: string;
  medium: { field: ThresholdField; label: string };
  high: { field: ThresholdField; label: string };
  validate: (value: string) => string | null;
  orderError: (medium: string, high: string) => string | null;
};

const FIELD_ORDER: readonly ThresholdField[] = [
  "leverageMedium",
  "leverageHigh",
  "mmrMedium",
  "mmrHigh",
  "distanceMedium",
  "distanceHigh",
  "ltvMedium",
  "ltvHigh",
];

const METRIC_ROWS: readonly MetricConfig[] = [
  {
    id: "realLeverage",
    label: "Real leverage",
    direction: "at or above",
    help: LEVERAGE_HELP,
    unit: "x",
    medium: { field: "leverageMedium", label: "Real leverage medium threshold" },
    high: { field: "leverageHigh", label: "Real leverage high threshold" },
    validate: leverageThresholdError,
    orderError: thresholdOrderError,
  },
  {
    id: "maintenanceMarginRatio",
    label: "Maintenance margin ratio (MMR)",
    direction: "at or above",
    help: MMR_HELP,
    unit: "%",
    medium: { field: "mmrMedium", label: "Maintenance margin ratio medium threshold" },
    high: { field: "mmrHigh", label: "Maintenance margin ratio high threshold" },
    validate: rateThresholdError,
    orderError: thresholdOrderError,
  },
  {
    id: "liquidationDistance",
    label: "Liquidation distance",
    direction: "at or below",
    help: DISTANCE_HELP,
    unit: "%",
    medium: { field: "distanceMedium", label: "Liquidation distance medium threshold" },
    high: { field: "distanceHigh", label: "Liquidation distance high threshold" },
    validate: rateThresholdError,
    orderError: invertedThresholdOrderError,
  },
  {
    id: "loanLtv",
    label: "Loan LTV",
    direction: "at or above",
    help: LTV_HELP,
    unit: "%",
    medium: { field: "ltvMedium", label: "Loan LTV medium threshold" },
    high: { field: "ltvHigh", label: "Loan LTV high threshold" },
    validate: rateThresholdError,
    orderError: thresholdOrderError,
  },
];

function metricForField(field: ThresholdField): MetricConfig {
  const metric = METRIC_ROWS.find((row) => row.medium.field === field || row.high.field === field);
  if (!metric) throw new Error(`Unknown threshold field: ${field}`);
  return metric;
}

function thresholdValues(thresholds: RiskThresholds): ThresholdValues {
  return {
    leverageMedium: thresholds.metrics.realLeverage.mediumThreshold,
    leverageHigh: thresholds.metrics.realLeverage.highThreshold,
    mmrMedium: ratioToPercent(thresholds.metrics.maintenanceMarginRatio.mediumThreshold),
    mmrHigh: ratioToPercent(thresholds.metrics.maintenanceMarginRatio.highThreshold),
    distanceMedium: ratioToPercent(thresholds.metrics.liquidationDistance.mediumThreshold),
    distanceHigh: ratioToPercent(thresholds.metrics.liquidationDistance.highThreshold),
    ltvMedium: ratioToPercent(thresholds.metrics.loanLtv.mediumThreshold),
    ltvHigh: ratioToPercent(thresholds.metrics.loanLtv.highThreshold),
  };
}

function metricsBody(values: ThresholdValues) {
  return {
    realLeverage: {
      mediumThreshold: values.leverageMedium.trim(),
      highThreshold: values.leverageHigh.trim(),
    },
    maintenanceMarginRatio: {
      mediumThreshold: percentToRatio(values.mmrMedium.trim()),
      highThreshold: percentToRatio(values.mmrHigh.trim()),
    },
    liquidationDistance: {
      mediumThreshold: percentToRatio(values.distanceMedium.trim()),
      highThreshold: percentToRatio(values.distanceHigh.trim()),
    },
    loanLtv: {
      mediumThreshold: percentToRatio(values.ltvMedium.trim()),
      highThreshold: percentToRatio(values.ltvHigh.trim()),
    },
  };
}

export function PortfolioThresholdsForm({
  portfolioId,
  initial,
  onSaved,
  onReload,
  onDirtyChange,
}: {
  portfolioId: string;
  initial: RiskThresholds;
  onSaved: (next: RiskThresholds) => void;
  onReload: () => Promise<RiskThresholds>;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const write = useAuthenticatedWrite();
  const [baseline, setBaseline] = useState(initial);
  const [values, setValues] = useState<ThresholdValues>(() => thresholdValues(initial));
  const [fieldErrors, setFieldErrors] = useState<RiskFieldErrors>({});
  const [saveError, setSaveError] = useState<string | null>(null);
  const [needsReload, setNeedsReload] = useState(false);
  const [busy, setBusy] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const statusTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const inputs = useRef<Partial<Record<ThresholdField, HTMLInputElement | null>>>({});

  const baselineValues = thresholdValues(baseline);
  const dirty = FIELD_ORDER.some((field) => values[field].trim() !== baselineValues[field]);

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  useEffect(() => {
    return () => {
      if (statusTimer.current) clearTimeout(statusTimer.current);
    };
  }, []);

  function focusField(field: ThresholdField) {
    inputs.current[field]?.focus();
  }

  function clearFieldError(field: ThresholdField) {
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

  function updateValue(field: ThresholdField, value: string) {
    setValues((current) => ({ ...current, [field]: value }));
    clearFieldError(field);
    edited();
  }

  function validateField(field: ThresholdField) {
    const metric = metricForField(field);
    setFieldErrors((current) => {
      const next = { ...current };
      const message = metric.validate(values[field]);
      if (message) next[field] = message;
      else delete next[field];
      return next;
    });
  }

  function collectedErrors(): RiskFieldErrors {
    const errors: RiskFieldErrors = {};
    for (const metric of METRIC_ROWS) {
      const mediumMessage = metric.validate(values[metric.medium.field]);
      const highMessage = metric.validate(values[metric.high.field]);
      if (mediumMessage) errors[metric.medium.field] = mediumMessage;
      if (highMessage) errors[metric.high.field] = highMessage;
      if (!mediumMessage && !highMessage) {
        const order = metric.orderError(values[metric.medium.field], values[metric.high.field]);
        if (order) errors[metric.medium.field] = order;
      }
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
    setValues(thresholdValues(next));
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
          body: { metrics: metricsBody(values) },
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

  return (
    <form
      className={`${shared.form} ${styles.configForm} ${styles.thresholdForm}`}
      onSubmit={(event) => void onSubmit(event)}
      noValidate
    >
      <div className={styles.metricTable}>
        <div className={styles.metricHead} aria-hidden="true">
          <span />
          <span>Medium threshold</span>
          <span>High threshold</span>
        </div>
        {METRIC_ROWS.map((metric) => (
          <ThresholdRow
            key={metric.id}
            metric={metric}
            values={values}
            errors={fieldErrors}
            disabled={busy}
            onChange={updateValue}
            onBlur={validateField}
            registerInput={(field, node) => {
              inputs.current[field] = node;
            }}
          />
        ))}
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
      </div>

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

function ThresholdRow({
  metric,
  values,
  errors,
  disabled,
  onChange,
  onBlur,
  registerInput,
}: {
  metric: MetricConfig;
  values: ThresholdValues;
  errors: RiskFieldErrors;
  disabled: boolean;
  onChange: (field: ThresholdField, value: string) => void;
  onBlur: (field: ThresholdField) => void;
  registerInput: (field: ThresholdField, node: HTMLInputElement | null) => void;
}) {
  const baseId = useId();
  const hintId = `${baseId}-hint`;
  const directionId = `${baseId}-direction`;
  const mediumErrorId = `${baseId}-medium-error`;
  const highErrorId = `${baseId}-high-error`;

  const mediumError = errors[metric.medium.field];
  const highError = errors[metric.high.field];
  const mediumDescribedBy = `${directionId} ${hintId}${mediumError ? ` ${mediumErrorId}` : ""}`;
  const highDescribedBy = `${directionId} ${hintId}${highError ? ` ${highErrorId}` : ""}`;

  return (
    <div className={styles.metricRow}>
      <div className={styles.metricDesc}>
        <HoverDetails
          name={`About ${metric.label}`}
          panelClassName={styles.helpPanel}
          label={<span className={styles.metricName}>{metric.label}</span>}
        >
          <p className={styles.helpText}>{metric.help}</p>
        </HoverDetails>
        <span id={directionId} className={styles.metricDir}>
          {metric.direction}
        </span>
        <span id={hintId} className={shared.srOnly}>
          {metric.help}
        </span>
      </div>

      <div className={styles.thresholdCell}>
        <span className={styles.mobileLabel} aria-hidden="true">
          Medium threshold
        </span>
        <div className={styles.inputWithUnit}>
          <TextInput
            ref={(node) => registerInput(metric.medium.field, node)}
            inputMode="decimal"
            autoComplete="off"
            value={values[metric.medium.field]}
            disabled={disabled}
            aria-label={metric.medium.label}
            aria-invalid={Boolean(mediumError)}
            aria-describedby={mediumDescribedBy}
            onChange={(event) => onChange(metric.medium.field, event.target.value)}
            onBlur={() => onBlur(metric.medium.field)}
          />
          <span className={styles.unit} aria-hidden="true">
            {metric.unit}
          </span>
        </div>
        {mediumError ? (
          <p id={mediumErrorId} className={styles.fieldError} role="alert">
            {mediumError}
          </p>
        ) : null}
      </div>

      <div className={styles.thresholdCell}>
        <span className={styles.mobileLabel} aria-hidden="true">
          High threshold
        </span>
        <div className={styles.inputWithUnit}>
          <TextInput
            ref={(node) => registerInput(metric.high.field, node)}
            inputMode="decimal"
            autoComplete="off"
            value={values[metric.high.field]}
            disabled={disabled}
            aria-label={metric.high.label}
            aria-invalid={Boolean(highError)}
            aria-describedby={highDescribedBy}
            onChange={(event) => onChange(metric.high.field, event.target.value)}
            onBlur={() => onBlur(metric.high.field)}
          />
          <span className={styles.unit} aria-hidden="true">
            {metric.unit}
          </span>
        </div>
        {highError ? (
          <p id={highErrorId} className={styles.fieldError} role="alert">
            {highError}
          </p>
        ) : null}
      </div>
    </div>
  );
}
