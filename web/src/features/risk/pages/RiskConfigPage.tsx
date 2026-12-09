import {
  keys,
  postRiskChannelTest,
  problemMessage,
  putRiskConfig,
  type RiskChannelConfig,
  type RiskConfig,
} from "@/api";
import { useRiskConfig } from "@/features/risk/hooks/useRiskConfig";
import {
  chatIdError,
  invertedThresholdOrderError,
  leverageThresholdError,
  rateThresholdError,
  thresholdOrderError,
  tokenError,
  type RiskField,
  type RiskFieldErrors,
} from "@/features/risk/lib/riskForm";
import { iconSize } from "@/shared/icons/iconSizes";
import { formatRelativeTime } from "@/shared/lib/datetime";
import { useAuthenticatedWrite } from "@/shared/lib/useAuthenticatedWrite";
import { useSessionScope } from "@/shared/lib/session";
import { ActionButton } from "@/shared/ui/ActionButton";
import { Badge } from "@/shared/ui/Badge";
import { TextInput, Toggle } from "@/shared/ui/FormControls";
import { PasswordInput } from "@/shared/ui/PasswordInput";
import { QueryRecovery } from "@/shared/ui/QueryRecovery";
import { SegmentedControl } from "@/shared/ui/SegmentedControl";
import { useQueryClient } from "@tanstack/react-query";
import { Check, Lock, TriangleAlert } from "lucide-react";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { useSearchParams } from "react-router";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

type ConfigTab = "thresholds" | "channels";

type ChannelKey = "warning" | "critical";

type ChannelForm = {
  enabled: boolean;
  chatId: string;
  tokenInput: string;
  tokenEditing: boolean;
  stagedToken: boolean;
  testing: boolean;
  testStatus: string | null;
  testError: string | null;
};

const LEAD =
  "Risk policy sets when an account counts as medium or high risk, and where each alert is delivered. The policy applies to every portfolio you own. Saved thresholds reach the Overview warning on its next read and the Telegram alert on the next collection cycle.";

const CONFLICT = "These settings changed elsewhere. Reload the latest values before saving.";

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
  "warningToken",
  "warningChatId",
  "criticalToken",
  "criticalChatId",
];

export function RiskConfigPage() {
  const query = useRiskConfig();
  const queryClient = useQueryClient();
  const { userId } = useSessionScope();
  return (
    <section className={styles.page}>
      <p className={shared.lead}>{LEAD}</p>
      <QueryRecovery query={query} fallback="Risk settings could not be loaded." />
      {query.data ? (
        <RiskConfigForm
          initial={query.data}
          onSaved={(next) => {
            queryClient.setQueryData(keys.riskConfig(userId), next);
          }}
          onReload={async () => {
            const result = await query.refetch();
            if (result.error) throw result.error;
            if (!result.data) throw new Error("Risk settings could not be loaded.");
            return result.data;
          }}
        />
      ) : query.isPending ? (
        <p className={shared.muted}>Loading risk settings.</p>
      ) : null}
    </section>
  );
}

function channelForm(channel: RiskChannelConfig): ChannelForm {
  return {
    enabled: channel.enabled,
    chatId: channel.chatId,
    tokenInput: "",
    tokenEditing: !channel.tokenConfigured,
    stagedToken: false,
    testing: false,
    testStatus: null,
    testError: null,
  };
}

function RiskConfigForm({
  initial,
  onSaved,
  onReload,
}: {
  initial: RiskConfig;
  onSaved: (next: RiskConfig) => void;
  onReload: () => Promise<RiskConfig>;
}) {
  const write = useAuthenticatedWrite();
  const [searchParams, setSearchParams] = useSearchParams();
  const tab: ConfigTab = searchParams.get("tab") === "channels" ? "channels" : "thresholds";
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
  const [warning, setWarning] = useState(() => channelForm(initial.channels.warning));
  const [critical, setCritical] = useState(() => channelForm(initial.channels.critical));
  const [fieldErrors, setFieldErrors] = useState<RiskFieldErrors>({});
  const [saveError, setSaveError] = useState<string | null>(null);
  const [needsReload, setNeedsReload] = useState(false);
  const [busy, setBusy] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const [pendingFocus, setPendingFocus] = useState<RiskField | null>(null);
  const statusTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const leverageLabelId = useId();
  const mmrLabelId = useId();
  const distanceLabelId = useId();
  const ltvLabelId = useId();
  const warningBaseId = useId();
  const criticalBaseId = useId();
  const leverageMediumRef = useRef<HTMLInputElement>(null);
  const leverageHighRef = useRef<HTMLInputElement>(null);
  const mmrMediumRef = useRef<HTMLInputElement>(null);
  const mmrHighRef = useRef<HTMLInputElement>(null);
  const distanceMediumRef = useRef<HTMLInputElement>(null);
  const distanceHighRef = useRef<HTMLInputElement>(null);
  const ltvMediumRef = useRef<HTMLInputElement>(null);
  const ltvHighRef = useRef<HTMLInputElement>(null);
  const warningChatRef = useRef<HTMLInputElement>(null);
  const warningTokenRef = useRef<HTMLInputElement>(null);
  const criticalChatRef = useRef<HTMLInputElement>(null);
  const criticalTokenRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    return () => {
      if (statusTimer.current) clearTimeout(statusTimer.current);
    };
  }, []);

  // The tab is URL-backed, so React Router applies it in a transition. Keep the
  // pending field until the target panel has actually mounted, then focus it.
  useEffect(() => {
    if (busy || pendingFocus === null) return;
    let target: HTMLInputElement | null = null;
    switch (pendingFocus) {
      case "leverageMedium":
        target = leverageMediumRef.current;
        break;
      case "leverageHigh":
        target = leverageHighRef.current;
        break;
      case "mmrMedium":
        target = mmrMediumRef.current;
        break;
      case "mmrHigh":
        target = mmrHighRef.current;
        break;
      case "distanceMedium":
        target = distanceMediumRef.current;
        break;
      case "distanceHigh":
        target = distanceHighRef.current;
        break;
      case "ltvMedium":
        target = ltvMediumRef.current;
        break;
      case "ltvHigh":
        target = ltvHighRef.current;
        break;
      case "warningChatId":
        target = warningChatRef.current;
        break;
      case "warningToken":
        target = warningTokenRef.current;
        break;
      case "criticalChatId":
        target = criticalChatRef.current;
        break;
      case "criticalToken":
        target = criticalTokenRef.current;
        break;
    }
    if (!target) return;
    target.focus();
    setPendingFocus(null);
  }, [busy, pendingFocus, tab]);

  const testing = warning.testing || critical.testing;
  const thresholdsDirty =
    leverageMedium.trim() !== baseline.metrics.realLeverage.mediumThreshold ||
    leverageHigh.trim() !== baseline.metrics.realLeverage.highThreshold ||
    mmrMedium.trim() !== baseline.metrics.maintenanceMarginRatio.mediumThreshold ||
    mmrHigh.trim() !== baseline.metrics.maintenanceMarginRatio.highThreshold ||
    distanceMedium.trim() !== baseline.metrics.liquidationDistance.mediumThreshold ||
    distanceHigh.trim() !== baseline.metrics.liquidationDistance.highThreshold ||
    ltvMedium.trim() !== baseline.metrics.loanLtv.mediumThreshold ||
    ltvHigh.trim() !== baseline.metrics.loanLtv.highThreshold;
  const channelsDirty =
    warning.enabled !== baseline.channels.warning.enabled ||
    warning.chatId.trim() !== baseline.channels.warning.chatId ||
    warning.tokenInput.trim() !== "" ||
    critical.enabled !== baseline.channels.critical.enabled ||
    critical.chatId.trim() !== baseline.channels.critical.chatId ||
    critical.tokenInput.trim() !== "";

  function selectTab(next: ConfigTab) {
    const params = new URLSearchParams(searchParams);
    params.set("tab", next);
    setSearchParams(params, { replace: true });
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
    setWarning((current) => ({ ...current, testStatus: null, testError: null }));
    setCritical((current) => ({ ...current, testStatus: null, testError: null }));
  }

  function updateChannel(channel: ChannelKey, patch: Partial<ChannelForm>) {
    if (channel === "warning") setWarning((current) => ({ ...current, ...patch }));
    else setCritical((current) => ({ ...current, ...patch }));
  }

  function channelOf(channel: ChannelKey): ChannelForm {
    return channel === "warning" ? warning : critical;
  }

  function storedTokenOf(channel: ChannelKey): boolean {
    return channel === "warning"
      ? baseline.channels.warning.tokenConfigured
      : baseline.channels.critical.tokenConfigured;
  }

  function channelLabel(channel: ChannelKey): string {
    return channel === "warning" ? "warning channel" : "critical channel";
  }

  function requestFocus(field: RiskField) {
    if (fieldTab(field) !== tab) selectTab(fieldTab(field));
    setPendingFocus(field);
  }

  function fieldTab(field: RiskField): ConfigTab {
    return field === "leverageMedium" ||
      field === "leverageHigh" ||
      field === "mmrMedium" ||
      field === "mmrHigh" ||
      field === "distanceMedium" ||
      field === "distanceHigh" ||
      field === "ltvMedium" ||
      field === "ltvHigh"
      ? "thresholds"
      : "channels";
  }

  function focusFirstInvalid(errors: RiskFieldErrors) {
    const first = FIELD_ORDER.find((field) => errors[field]);
    if (!first) return;
    requestFocus(first);
  }

  function channelErrors(channel: ChannelKey): RiskFieldErrors {
    const form = channelOf(channel);
    const errors: RiskFieldErrors = {};
    const required = form.enabled && !storedTokenOf(channel);
    const tokenMessage = tokenError(form.tokenInput, required);
    if (tokenMessage)
      errors[channel === "warning" ? "warningToken" : "criticalToken"] = tokenMessage;
    const chatMessage = chatIdError(form.chatId, form.enabled);
    if (chatMessage) {
      errors[channel === "warning" ? "warningChatId" : "criticalChatId"] = chatMessage;
    }
    return errors;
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
    return { ...errors, ...channelErrors("warning"), ...channelErrors("critical") };
  }

  function noteSaved() {
    setStatus(SAVED_JUST_NOW);
    if (statusTimer.current) clearTimeout(statusTimer.current);
    statusTimer.current = setTimeout(() => setStatus(SAVED), 60_000);
  }

  function accept(config: RiskConfig, justSaved: boolean) {
    if (statusTimer.current) {
      clearTimeout(statusTimer.current);
      statusTimer.current = null;
    }
    setBaseline(config);
    setLeverageMedium(config.metrics.realLeverage.mediumThreshold);
    setLeverageHigh(config.metrics.realLeverage.highThreshold);
    setMmrMedium(config.metrics.maintenanceMarginRatio.mediumThreshold);
    setMmrHigh(config.metrics.maintenanceMarginRatio.highThreshold);
    setDistanceMedium(config.metrics.liquidationDistance.mediumThreshold);
    setDistanceHigh(config.metrics.liquidationDistance.highThreshold);
    setLtvMedium(config.metrics.loanLtv.mediumThreshold);
    setLtvHigh(config.metrics.loanLtv.highThreshold);
    setWarning(channelForm(config.channels.warning));
    setCritical(channelForm(config.channels.critical));
    setFieldErrors({});
    setSaveError(null);
    setNeedsReload(false);
    if (config.version === 0) setStatus(null);
    else if (justSaved) noteSaved();
    else setStatus(SAVED);
  }

  function tokenToSend(channel: ChannelKey): string {
    return channelOf(channel).tokenInput.trim();
  }

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (busy || reloading || testing || needsReload) return;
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
      const warningToken = tokenToSend("warning");
      const criticalToken = tokenToSend("critical");
      const result = await write(() =>
        putRiskConfig({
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
            channels: {
              warning: {
                enabled: warning.enabled,
                chatId: warning.chatId.trim(),
                ...(warningToken === "" ? {} : { token: warningToken }),
              },
              critical: {
                enabled: critical.enabled,
                chatId: critical.chatId.trim(),
                ...(criticalToken === "" ? {} : { token: criticalToken }),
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
      if (result.response?.status === 503 && (warningToken !== "" || criticalToken !== "")) {
        const channel: ChannelKey = warningToken !== "" ? "warning" : "critical";
        updateChannel(channel, { tokenEditing: true });
        setFieldErrors({
          [channel === "warning" ? "warningToken" : "criticalToken"]: problemMessage(
            result.error,
            "The instance master key is required to store the bot token. Clear the token to save the other settings.",
          ),
        });
        selectTab("channels");
        setPendingFocus(channel === "warning" ? "warningToken" : "criticalToken");
        return;
      }
      if (result.error || !result.data) {
        setSaveError(problemMessage(result.error, "The risk settings could not be saved."));
        return;
      }
      accept(result.data, true);
      onSaved(result.data);
    } catch (cause) {
      setSaveError(
        problemMessage(cause, "The risk settings could not be saved. Check the network and retry."),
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
      setSaveError(problemMessage(cause, "The risk settings could not be loaded."));
    } finally {
      setReloading(false);
    }
  }

  function startReplace(channel: ChannelKey) {
    updateChannel(channel, { tokenEditing: true, tokenInput: "", stagedToken: false });
    clearFieldError(channel === "warning" ? "warningToken" : "criticalToken");
    edited();
  }

  function stageToken(channel: ChannelKey) {
    const form = channelOf(channel);
    const field = channel === "warning" ? "warningToken" : "criticalToken";
    const message = tokenError(form.tokenInput, true);
    if (message) {
      setFieldErrors((current) => ({ ...current, [field]: message }));
      requestFocus(field);
      return;
    }
    updateChannel(channel, {
      tokenInput: form.tokenInput.trim(),
      tokenEditing: false,
      stagedToken: true,
    });
    clearFieldError(field);
    edited();
  }

  function cancelReplace(channel: ChannelKey) {
    updateChannel(channel, { tokenEditing: false, tokenInput: "", stagedToken: false });
    clearFieldError(channel === "warning" ? "warningToken" : "criticalToken");
    edited();
  }

  function canTest(channel: ChannelKey): boolean {
    const form = channelOf(channel);
    return (
      !busy &&
      !reloading &&
      !testing &&
      tokenError(form.tokenInput, !storedTokenOf(channel)) === null &&
      chatIdError(form.chatId, true) === null
    );
  }

  async function sendTest(channel: ChannelKey) {
    if (!canTest(channel)) return;
    const form = channelOf(channel);
    const token = form.tokenInput.trim();
    updateChannel(channel, { testing: true, testStatus: null, testError: null });
    try {
      const result = await write(() =>
        postRiskChannelTest({
          path: { alertType: channel },
          body: {
            chatId: form.chatId.trim(),
            ...(token === "" ? {} : { token }),
          },
        }),
      );
      if (result.error || !result.data) {
        updateChannel(channel, {
          testError: problemMessage(result.error, "The test message could not be sent."),
        });
        return;
      }
      const { chatTitle, messageId, sentAt, botUsername } = result.data;
      const bot = botUsername ? ` · @${botUsername}` : "";
      updateChannel(channel, {
        testStatus: `Delivered to "${chatTitle}" at ${clockTime(sentAt)} · message ${messageId}${bot}`,
      });
    } catch (cause) {
      updateChannel(channel, {
        testError: problemMessage(
          cause,
          "The test message could not be sent. Check the network and retry.",
        ),
      });
    } finally {
      updateChannel(channel, { testing: false });
    }
  }

  function renderChannel(channel: ChannelKey) {
    const form = channelOf(channel);
    const configured = storedTokenOf(channel);
    const baseId = channel === "warning" ? warningBaseId : criticalBaseId;
    const field = channel === "warning" ? "warningToken" : "criticalToken";
    const chatField = channel === "warning" ? "warningChatId" : "criticalChatId";
    const tokenErrorId = `${baseId}-token-error`;
    const chatErrorId = `${baseId}-chat-error`;
    const tokenHintId = `${baseId}-token-hint`;
    const chatHintId = `${baseId}-chat-hint`;
    const tokenDescribedBy = `${tokenHintId}${fieldErrors[field] ? ` ${tokenErrorId}` : ""}`;
    const chatDescribedBy = `${chatHintId}${fieldErrors[chatField] ? ` ${chatErrorId}` : ""}`;
    const warningChannel = channel === "warning";
    return (
      <section className={styles.card} aria-labelledby={`${baseId}-title`}>
        <div className={styles.channelHead}>
          <div className={styles.channelTitle}>
            <Badge tone={warningChannel ? "warn" : "bad"}>
              {warningChannel ? "WARNING" : "CRITICAL"}
            </Badge>
            <h2 id={`${baseId}-title`}>
              {warningChannel ? "Warning channel" : "Critical channel"}
            </h2>
          </div>
          <p className={styles.cardSub}>
            {warningChannel
              ? "Delivers accounts at MEDIUM risk. One message per portfolio per cycle."
              : "Delivers accounts at HIGH risk. One message per portfolio per cycle."}
          </p>
        </div>

        <div className={styles.toggleRow}>
          <Toggle
            checked={form.enabled}
            disabled={busy}
            onCheckedChange={(checked) => {
              updateChannel(channel, { enabled: checked });
              clearFieldError(chatField);
              clearFieldError(field);
              edited();
            }}
          >
            {warningChannel
              ? "Send MEDIUM risk alerts to Telegram"
              : "Send HIGH risk alerts to Telegram"}
          </Toggle>
          <p className={styles.hint}>Repeats every cycle while the level holds.</p>
        </div>

        <div className={shared.field}>
          <span>Bot token</span>
          {configured && !form.tokenEditing ? (
            <>
              <div className={styles.secretRow}>
                <span className={styles.secretIcon} aria-hidden="true">
                  <Lock size={iconSize.sm} />
                </span>
                <span className={styles.secretText}>
                  <span className={styles.secretTitle}>Configured</span>
                  <span className={styles.secretMeta}>
                    Sealed with the master key · updated{" "}
                    {formatRelativeTime(
                      warningChannel
                        ? baseline.channels.warning.tokenSetAt
                        : baseline.channels.critical.tokenSetAt,
                    )}
                  </span>
                </span>
                <ActionButton
                  type="button"
                  tone="secondary"
                  disabled={busy}
                  onClick={() => startReplace(channel)}
                >
                  Replace
                </ActionButton>
              </div>
              {form.stagedToken ? (
                <p className={styles.hint}>
                  A replacement token is ready; save the form to store it.
                </p>
              ) : null}
            </>
          ) : (
            <>
              <PasswordInput
                id={`${baseId}-token`}
                ref={warningChannel ? warningTokenRef : criticalTokenRef}
                fieldName={`${channelLabel(channel)} bot token`}
                aria-label={
                  warningChannel ? "Warning channel bot token" : "Critical channel bot token"
                }
                autoComplete="off"
                value={form.tokenInput}
                disabled={busy}
                aria-invalid={Boolean(fieldErrors[field])}
                aria-describedby={tokenDescribedBy}
                onChange={(event) => {
                  updateChannel(channel, { tokenInput: event.target.value });
                  clearFieldError(field);
                  edited();
                }}
                onBlur={() =>
                  setFieldErrors((current) => ({
                    ...current,
                    [field]: tokenError(form.tokenInput, form.enabled && !configured) ?? undefined,
                  }))
                }
              />
              {configured ? (
                <div className={shared.actions}>
                  <ActionButton
                    type="button"
                    tone="secondary"
                    disabled={busy}
                    onClick={() => stageToken(channel)}
                  >
                    Use token
                  </ActionButton>
                  <ActionButton
                    type="button"
                    tone="ghost"
                    disabled={busy}
                    onClick={() => cancelReplace(channel)}
                  >
                    Cancel
                  </ActionButton>
                </div>
              ) : null}
            </>
          )}
          <p id={tokenHintId} className={styles.hint}>
            Enter the BotFather token as id:secret. It is stored sealed and never returned by the
            API.
          </p>
          {fieldErrors[field] ? (
            <p id={tokenErrorId} className={styles.fieldError} role="alert">
              {fieldErrors[field]}
            </p>
          ) : null}
        </div>

        <div className={shared.field}>
          <label htmlFor={`${baseId}-chat`}>Chat ID</label>
          <TextInput
            id={`${baseId}-chat`}
            ref={warningChannel ? warningChatRef : criticalChatRef}
            value={form.chatId}
            disabled={busy}
            autoComplete="off"
            aria-invalid={Boolean(fieldErrors[chatField])}
            aria-describedby={chatDescribedBy}
            onChange={(event) => {
              updateChannel(channel, { chatId: event.target.value });
              clearFieldError(chatField);
              edited();
            }}
            onBlur={() =>
              setFieldErrors((current) => ({
                ...current,
                [chatField]: chatIdError(form.chatId, form.enabled) ?? undefined,
              }))
            }
          />
          <p id={chatHintId} className={styles.hint}>
            Numeric group or channel ID, or @username for a public channel.
          </p>
          {fieldErrors[chatField] ? (
            <p id={chatErrorId} className={styles.fieldError} role="alert">
              {fieldErrors[chatField]}
            </p>
          ) : null}
        </div>

        <div className={styles.testRow}>
          <ActionButton
            type="button"
            disabled={!canTest(channel)}
            onClick={() => void sendTest(channel)}
          >
            Send test message
          </ActionButton>
          {form.testStatus ? (
            <p className={styles.testStatus} role="status">
              <Check size={iconSize.xs} aria-hidden="true" />
              {form.testStatus}
            </p>
          ) : null}
        </div>
        {form.testError ? (
          <div className={shared.alert} role="alert">
            <p>The test message was rejected.</p>
            <p>{form.testError}</p>
          </div>
        ) : null}
      </section>
    );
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
      <SegmentedControl<ConfigTab>
        value={tab}
        onChange={selectTab}
        label="Risk configuration sections"
        options={[
          {
            value: "thresholds",
            label: "Thresholds",
            dirty: tab !== "thresholds" && thresholdsDirty,
          },
          {
            value: "channels",
            label: "Alert channels",
            dirty: tab !== "channels" && channelsDirty,
          },
        ]}
      />

      {tab === "thresholds" ? (
        <div role="tabpanel" aria-label="Thresholds">
          <section className={styles.card}>
            <div className={styles.cardHead}>
              <h2>Thresholds</h2>
              <p className={styles.cardSub}>
                An account is rated when a metric is known, an adjusted-equity rule applies, or a
                known empty account confirms zero exposure. Each row names its comparison direction.
                MMR, distance, and LTV are ratios: 0.025 = 2.5%.
              </p>
            </div>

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
                    <p
                      id={`${leverageLabelId}-high-error`}
                      className={styles.fieldError}
                      role="alert"
                    >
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
                    Maintenance margin ÷ adjusted equity. Accepts 0.0001 to 10 with up to 4
                    decimals.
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
                    <p
                      id={`${distanceLabelId}-high-error`}
                      className={styles.fieldError}
                      role="alert"
                    >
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
                  A metric reaches its medium threshold. Sends a <strong>WARNING</strong> to the
                  warning channel.
                </span>
              </div>
              <div className={styles.levelRow}>
                <Badge tone="bad">HIGH</Badge>
                <span>
                  A metric reaches its high threshold. Sends a <strong>CRITICAL</strong> to the
                  critical channel.
                </span>
              </div>
              <p className={styles.levelNote}>
                <TriangleAlert size={iconSize.xs} aria-hidden="true" />
                Negative adjusted equity is HIGH immediately. Zero equity is HIGH only when a known
                open position exists; a known empty account stays NORMAL while its MMR is below the
                medium threshold.
              </p>
            </div>

            <details className={styles.disclosure}>
              <summary>What is rated</summary>
              <p>
                Real leverage, MMR, and liquidation distance are rated for Binance portfolio margin,
                Binance classic USDⓈ-M futures, OKX trading, Bybit unified, and Kraken unified main
                or separate Multi-M. The distance uses the closest position whose report carries a
                positive liquidation price and Mark; positions without one do not rate it. Loan LTV
                is rated for selected Loans accounts on Binance Flexible Loan and OKX Flexible Loan
                and uses the highest LTV the platform reports across that account's loan positions.
                A loans account with a successful empty report is NORMAL. Binance classic COIN-M,
                spot cross-margin, and isolated-margin wallets expose no account-level maintenance
                margin and stay outside this rating. An account in these scopes with a report but no
                known metric is named in a notice above the tree and never sends an alert. A stale
                report still uses its last known values.
              </p>
            </details>
          </section>
        </div>
      ) : (
        <div role="tabpanel" aria-label="Alert channels">
          <p className={styles.panelLead}>
            Each channel is independent and may use the same bot token and chat ID. Accounts at
            MEDIUM risk go only to the warning channel; accounts at HIGH risk go only to the
            critical channel. Alerts repeat after every collection cycle while the level holds.
          </p>
          {renderChannel("warning")}
          {renderChannel("critical")}
        </div>
      )}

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
        <ActionButton
          type="submit"
          tone="primary"
          disabled={busy || reloading || testing || needsReload}
        >
          Save
        </ActionButton>
        {status && !thresholdsDirty && !channelsDirty ? (
          <span className={shared.muted} role="status">
            {status}
          </span>
        ) : null}
      </div>
    </form>
  );
}

function clockTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("en-GB", {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(date);
}
