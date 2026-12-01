import { keys, postRiskTelegramTest, problemMessage, putRiskConfig, type RiskConfig } from "@/api";
import { useRiskConfig } from "@/features/risk/hooks/useRiskConfig";
import {
  chatIdError,
  thresholdError,
  tokenError,
  type RiskField,
  type RiskFieldErrors,
} from "@/features/risk/lib/riskForm";
import { iconSize } from "@/shared/icons/iconSizes";
import { formatRelativeTime } from "@/shared/lib/datetime";
import { useAuthenticatedWrite } from "@/shared/lib/useAuthenticatedWrite";
import { useSessionScope } from "@/shared/lib/session";
import { ActionButton } from "@/shared/ui/ActionButton";
import { TextInput, Toggle } from "@/shared/ui/FormControls";
import { PasswordInput } from "@/shared/ui/PasswordInput";
import { QueryRecovery } from "@/shared/ui/QueryRecovery";
import { useQueryClient } from "@tanstack/react-query";
import { Lock } from "lucide-react";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

const LEAD =
  "Config sets when an account counts as high leverage, and where that alert is delivered. One threshold drives both the Overview warning and the Telegram alert, across every portfolio you own. The alert uses saved settings from the next collection cycle; the Overview warning uses them on its next read.";

const CONFLICT = "These settings changed elsewhere. Reload the latest values before saving.";

const SAVED_JUST_NOW = "Saved just now";
const SAVED = "Saved";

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
  const thresholdId = useId();
  const thresholdHintId = useId();
  const thresholdErrorId = useId();
  const tokenId = useId();
  const tokenHintId = useId();
  const tokenErrorId = useId();
  const chatIdInputId = useId();
  const chatHintId = useId();
  const chatErrorId = useId();
  const thresholdRef = useRef<HTMLInputElement>(null);
  const tokenRef = useRef<HTMLInputElement>(null);
  const chatRef = useRef<HTMLInputElement>(null);
  const statusTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const [baseline, setBaseline] = useState(initial);
  const [threshold, setThreshold] = useState(initial.leverageThreshold);
  const [enabled, setEnabled] = useState(initial.telegram.enabled);
  const [chatId, setChatId] = useState(initial.telegram.chatId);
  const [tokenInput, setTokenInput] = useState("");
  const [tokenEditing, setTokenEditing] = useState(!initial.telegram.tokenConfigured);
  const [stagedToken, setStagedToken] = useState(false);
  const [fieldErrors, setFieldErrors] = useState<RiskFieldErrors>({});
  const [saveError, setSaveError] = useState<string | null>(null);
  const [needsReload, setNeedsReload] = useState(false);
  const [busy, setBusy] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testStatus, setTestStatus] = useState<string | null>(null);
  const [testError, setTestError] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);

  useEffect(() => {
    return () => {
      if (statusTimer.current) clearTimeout(statusTimer.current);
    };
  }, []);

  const tokenToSend = tokenInput.trim();
  const tokenConfigured = baseline.telegram.tokenConfigured;
  const dirty =
    threshold.trim() !== baseline.leverageThreshold ||
    enabled !== baseline.telegram.enabled ||
    chatId.trim() !== baseline.telegram.chatId ||
    tokenToSend !== "";
  const canTest =
    !testing &&
    !busy &&
    !reloading &&
    (tokenConfigured || tokenToSend !== "") &&
    chatIdError(chatId, true) === null;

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
    setTestStatus(null);
    setTestError(null);
  }

  function firstInvalidField(errors: RiskFieldErrors): RiskField | undefined {
    return (["leverageThreshold", "token", "chatId"] as const).find((field) => errors[field]);
  }

  function focusField(field: RiskField) {
    if (field === "leverageThreshold") thresholdRef.current?.focus();
    else if (field === "chatId") chatRef.current?.focus();
    else tokenRef.current?.focus();
  }

  function focusFirstInvalid(errors: RiskFieldErrors) {
    const first = firstInvalidField(errors);
    if (first) focusField(first);
  }

  function collectedErrors(): RiskFieldErrors {
    const errors: RiskFieldErrors = {};
    const thresholdMessage = thresholdError(threshold);
    if (thresholdMessage) errors.leverageThreshold = thresholdMessage;
    const tokenMessage = tokenError(tokenInput, enabled && !tokenConfigured);
    if (tokenMessage) errors.token = tokenMessage;
    const chatMessage = chatIdError(chatId, enabled);
    if (chatMessage) errors.chatId = chatMessage;
    return errors;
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
    setThreshold(config.leverageThreshold);
    setEnabled(config.telegram.enabled);
    setChatId(config.telegram.chatId);
    setTokenInput("");
    setTokenEditing(!config.telegram.tokenConfigured);
    setStagedToken(false);
    setFieldErrors({});
    setSaveError(null);
    setNeedsReload(false);
    setTestStatus(null);
    setTestError(null);
    if (config.version === 0) setStatus(null);
    else if (justSaved) noteSaved();
    else setStatus(SAVED);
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
      const result = await write(() =>
        putRiskConfig({
          headers: { "If-Edit-Version": String(baseline.version) },
          body: {
            leverageThreshold: threshold.trim(),
            telegram: {
              enabled,
              chatId: chatId.trim(),
              ...(tokenToSend === "" ? {} : { token: tokenToSend }),
            },
          },
        }),
      );
      if (result.response?.status === 412) {
        setNeedsReload(true);
        setSaveError(CONFLICT);
        return;
      }
      if (result.response?.status === 503 && tokenToSend !== "") {
        setTokenEditing(true);
        setFieldErrors({
          token: problemMessage(
            result.error,
            "The instance master key is required to store the bot token. Clear the token to save the other settings.",
          ),
        });
        window.setTimeout(() => tokenRef.current?.focus(), 0);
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

  function startReplace() {
    setTokenEditing(true);
    setTokenInput("");
    setStagedToken(false);
    clearFieldError("token");
    edited();
  }

  function stageToken() {
    const message = tokenError(tokenInput, true);
    if (message) {
      setFieldErrors((current) => ({ ...current, token: message }));
      tokenRef.current?.focus();
      return;
    }
    setTokenInput(tokenInput.trim());
    setTokenEditing(false);
    setStagedToken(true);
    clearFieldError("token");
    edited();
  }

  function cancelReplace() {
    setTokenEditing(false);
    setTokenInput("");
    setStagedToken(false);
    clearFieldError("token");
    edited();
  }

  async function sendTest() {
    if (!canTest) return;
    setTesting(true);
    setTestStatus(null);
    setTestError(null);
    try {
      const result = await write(() =>
        postRiskTelegramTest({
          body: {
            chatId: chatId.trim(),
            ...(tokenToSend === "" ? {} : { token: tokenToSend }),
          },
        }),
      );
      if (result.error || !result.data) {
        setTestError(problemMessage(result.error, "The test message could not be sent."));
        return;
      }
      const { chatTitle, messageId, sentAt, botUsername } = result.data;
      const bot = botUsername ? ` · @${botUsername}` : "";
      setTestStatus(
        `Delivered to "${chatTitle}" at ${clockTime(sentAt)} · message ${messageId}${bot}`,
      );
    } catch (cause) {
      setTestError(
        problemMessage(cause, "The test message could not be sent. Check the network and retry."),
      );
    } finally {
      setTesting(false);
    }
  }

  const thresholdDescribedBy = `${thresholdHintId}${
    fieldErrors.leverageThreshold ? ` ${thresholdErrorId}` : ""
  }`;
  const tokenDescribedBy = `${tokenHintId}${fieldErrors.token ? ` ${tokenErrorId}` : ""}`;
  const chatDescribedBy = `${chatHintId}${fieldErrors.chatId ? ` ${chatErrorId}` : ""}`;

  return (
    <form className={shared.form} onSubmit={(event) => void onSubmit(event)} noValidate>
      <section className={styles.card}>
        <h2>Leverage</h2>
        <div className={shared.field}>
          <label htmlFor={thresholdId}>High-leverage threshold</label>
          <div className={styles.inputWithUnit}>
            <TextInput
              id={thresholdId}
              ref={thresholdRef}
              className={styles.unitInput}
              value={threshold}
              disabled={busy}
              inputMode="decimal"
              autoComplete="off"
              aria-invalid={Boolean(fieldErrors.leverageThreshold)}
              aria-describedby={thresholdDescribedBy}
              onChange={(event) => {
                setThreshold(event.target.value);
                clearFieldError("leverageThreshold");
                edited();
              }}
              onBlur={() =>
                setFieldErrors((current) => ({
                  ...current,
                  leverageThreshold: thresholdError(threshold) ?? undefined,
                }))
              }
            />
            <span className={styles.unit} aria-hidden="true">
              x
            </span>
          </div>
          <p id={thresholdHintId} className={styles.hint}>
            An account is high leverage when its known real leverage is strictly above this value.
            Accepts 0.1 to 100 with up to two decimals.
          </p>
          {fieldErrors.leverageThreshold ? (
            <p id={thresholdErrorId} className={styles.fieldError} role="alert">
              {fieldErrors.leverageThreshold}
            </p>
          ) : null}
        </div>
      </section>

      <section className={styles.card}>
        <h2>Telegram alerts</h2>
        <div className={shared.field}>
          <Toggle
            checked={enabled}
            disabled={busy}
            onCheckedChange={(checked) => {
              setEnabled(checked);
              clearFieldError("chatId");
              clearFieldError("token");
              edited();
            }}
          >
            Send a risk alert after each collection cycle
          </Toggle>
          <p className={styles.hint}>The alert repeats every cycle while the condition holds.</p>
        </div>

        <div className={shared.field}>
          {tokenConfigured && !tokenEditing ? (
            <>
              <span>Bot token</span>
              <div className={styles.secretRow}>
                <span className={styles.secretIcon} aria-hidden="true">
                  <Lock size={iconSize.sm} />
                </span>
                <span className={styles.secretText}>
                  <span className={styles.secretTitle}>Configured</span>
                  <span className={styles.secretMeta}>
                    Sealed with the instance master key · updated{" "}
                    {formatRelativeTime(baseline.telegram.tokenSetAt)}
                  </span>
                </span>
                <ActionButton type="button" tone="secondary" disabled={busy} onClick={startReplace}>
                  Replace
                </ActionButton>
              </div>
              {stagedToken ? (
                <p className={styles.hint}>
                  A replacement token is ready; save the form to store it.
                </p>
              ) : null}
            </>
          ) : (
            <>
              <label htmlFor={tokenId}>Bot token</label>
              <PasswordInput
                id={tokenId}
                ref={tokenRef}
                fieldName="bot token"
                autoComplete="off"
                value={tokenInput}
                disabled={busy}
                aria-invalid={Boolean(fieldErrors.token)}
                aria-describedby={tokenDescribedBy}
                onChange={(event) => {
                  setTokenInput(event.target.value);
                  clearFieldError("token");
                  edited();
                }}
                onBlur={() =>
                  setFieldErrors((current) => ({
                    ...current,
                    token: tokenError(tokenInput, enabled && !tokenConfigured) ?? undefined,
                  }))
                }
              />
              {tokenConfigured ? (
                <div className={shared.actions}>
                  <ActionButton type="button" tone="secondary" disabled={busy} onClick={stageToken}>
                    Use token
                  </ActionButton>
                  <ActionButton type="button" tone="ghost" disabled={busy} onClick={cancelReplace}>
                    Cancel
                  </ActionButton>
                </div>
              ) : null}
            </>
          )}
          <p id={tokenHintId} className={styles.hint}>
            The stored token is never shown or returned by the API.
          </p>
          {fieldErrors.token ? (
            <p id={tokenErrorId} className={styles.fieldError} role="alert">
              {fieldErrors.token}
            </p>
          ) : null}
        </div>

        <div className={shared.field}>
          <label htmlFor={chatIdInputId}>Chat ID</label>
          <TextInput
            id={chatIdInputId}
            ref={chatRef}
            value={chatId}
            disabled={busy}
            autoComplete="off"
            aria-invalid={Boolean(fieldErrors.chatId)}
            aria-describedby={chatDescribedBy}
            onChange={(event) => {
              setChatId(event.target.value);
              clearFieldError("chatId");
              edited();
            }}
            onBlur={() =>
              setFieldErrors((current) => ({
                ...current,
                chatId: chatIdError(chatId, enabled) ?? undefined,
              }))
            }
          />
          <p id={chatHintId} className={styles.hint}>
            Numeric group or channel ID, or @username for a public channel.
          </p>
          {fieldErrors.chatId ? (
            <p id={chatErrorId} className={styles.fieldError} role="alert">
              {fieldErrors.chatId}
            </p>
          ) : null}
        </div>

        <div className={styles.testRow}>
          <ActionButton type="button" disabled={!canTest} onClick={() => void sendTest()}>
            Send test message
          </ActionButton>
          {testStatus ? (
            <p className={styles.testStatus} role="status">
              {testStatus}
            </p>
          ) : null}
        </div>
        {testError ? (
          <div className={shared.alert} role="alert">
            <p>The test message was rejected.</p>
            <p>{testError}</p>
          </div>
        ) : null}
      </section>

      {saveError ? (
        <p className={shared.alert} role="alert">
          {saveError}
        </p>
      ) : null}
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

      <div className={shared.actions}>
        <ActionButton
          type="submit"
          tone="primary"
          disabled={busy || reloading || testing || needsReload}
        >
          Save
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

function clockTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("en-GB", {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(date);
}
