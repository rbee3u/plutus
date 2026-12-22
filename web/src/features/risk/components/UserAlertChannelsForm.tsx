import {
  postRiskChannelTest,
  problemMessage,
  putRiskChannels,
  type RiskChannelConfig,
  type RiskChannelSettings,
} from "@/api";
import {
  chatIdError,
  tokenError,
  type RiskField,
  type RiskFieldErrors,
} from "@/features/risk/lib/riskForm";
import { iconSize } from "@/shared/icons/iconSizes";
import { formatRelativeTime } from "@/shared/lib/datetime";
import { useAuthenticatedWrite } from "@/shared/lib/useAuthenticatedWrite";
import { ActionButton } from "@/shared/ui/ActionButton";
import { Badge } from "@/shared/ui/Badge";
import { TextInput, Toggle } from "@/shared/ui/FormControls";
import { HoverDetails } from "@/shared/ui/HoverDetails";
import { PasswordInput } from "@/shared/ui/PasswordInput";
import { Check, Lock } from "lucide-react";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import styles from "@/features/risk/styles.module.css";
import shared from "@/shared/styles/page.module.css";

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

const CONFLICT = "These alert channels changed elsewhere. Reload the latest values before saving.";
const SAVED_JUST_NOW = "Saved just now";
const SAVED = "Saved";
const TOKEN_HINT =
  "Enter the BotFather token as id:secret. It is stored sealed and never returned by the API.";
const CHAT_HINT = "Numeric group or channel ID, or @username for a public channel.";

const FIELD_ORDER: readonly RiskField[] = [
  "warningToken",
  "warningChatId",
  "criticalToken",
  "criticalChatId",
];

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

export function UserAlertChannelsForm({
  initial,
  onSaved,
  onReload,
  onDirtyChange,
}: {
  initial: RiskChannelSettings;
  onSaved: (next: RiskChannelSettings) => void;
  onReload: () => Promise<RiskChannelSettings>;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const write = useAuthenticatedWrite();
  const [baseline, setBaseline] = useState(initial);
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

  const warningBaseId = useId();
  const criticalBaseId = useId();
  const warningChatRef = useRef<HTMLInputElement>(null);
  const warningTokenRef = useRef<HTMLInputElement>(null);
  const criticalChatRef = useRef<HTMLInputElement>(null);
  const criticalTokenRef = useRef<HTMLInputElement>(null);

  const testing = warning.testing || critical.testing;
  const dirty =
    warning.enabled !== baseline.channels.warning.enabled ||
    warning.chatId.trim() !== baseline.channels.warning.chatId ||
    warning.tokenInput.trim() !== "" ||
    critical.enabled !== baseline.channels.critical.enabled ||
    critical.chatId.trim() !== baseline.channels.critical.chatId ||
    critical.tokenInput.trim() !== "";

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  useEffect(() => {
    return () => {
      if (statusTimer.current) clearTimeout(statusTimer.current);
    };
  }, []);

  useEffect(() => {
    if (pendingFocus === null) return;
    let target: HTMLInputElement | null = null;
    switch (pendingFocus) {
      case "warningToken":
        target = warningTokenRef.current;
        break;
      case "warningChatId":
        target = warningChatRef.current;
        break;
      case "criticalToken":
        target = criticalTokenRef.current;
        break;
      case "criticalChatId":
        target = criticalChatRef.current;
        break;
    }
    if (!target) return;
    target.focus();
    setPendingFocus(null);
  }, [pendingFocus]);

  function requestFocus(field: RiskField) {
    setPendingFocus(field);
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

  function channelDescription(channel: ChannelKey): string {
    return channel === "warning"
      ? "Delivers accounts at MEDIUM risk. One message per portfolio per cycle."
      : "Delivers accounts at HIGH risk. One message per portfolio per cycle.";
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
    return { ...channelErrors("warning"), ...channelErrors("critical") };
  }

  function focusFirstInvalid(errors: RiskFieldErrors) {
    const first = FIELD_ORDER.find((field) => errors[field]);
    if (first) requestFocus(first);
  }

  function noteSaved() {
    setStatus(SAVED_JUST_NOW);
    if (statusTimer.current) clearTimeout(statusTimer.current);
    statusTimer.current = setTimeout(() => setStatus(SAVED), 60_000);
  }

  function accept(next: RiskChannelSettings, justSaved: boolean) {
    if (statusTimer.current) {
      clearTimeout(statusTimer.current);
      statusTimer.current = null;
    }
    setBaseline(next);
    setWarning(channelForm(next.channels.warning));
    setCritical(channelForm(next.channels.critical));
    setFieldErrors({});
    setSaveError(null);
    setNeedsReload(false);
    setPendingFocus(null);
    if (next.version === 0) setStatus(null);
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
        putRiskChannels({
          headers: { "If-Edit-Version": String(baseline.version) },
          body: {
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
        const message = problemMessage(
          result.error,
          "The instance master key is required to store the bot token. Clear the token to save the other settings.",
        );
        const submittedTokens: { channel: ChannelKey; field: RiskField }[] = [];
        if (warningToken !== "") {
          submittedTokens.push({ channel: "warning", field: "warningToken" });
        }
        if (criticalToken !== "") {
          submittedTokens.push({ channel: "critical", field: "criticalToken" });
        }
        const nextErrors: RiskFieldErrors = {};
        for (const submitted of submittedTokens) {
          updateChannel(submitted.channel, { tokenEditing: true });
          nextErrors[submitted.field] = message;
        }
        setFieldErrors(nextErrors);
        setPendingFocus(submittedTokens[0].field);
        return;
      }
      if (result.error || !result.data) {
        setSaveError(problemMessage(result.error, "The alert channels could not be saved."));
        return;
      }
      accept(result.data, true);
      onSaved(result.data);
    } catch (cause) {
      setSaveError(
        problemMessage(
          cause,
          "The alert channels could not be saved. Check the network and retry.",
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
      setSaveError(problemMessage(cause, "The alert channels could not be loaded."));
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
      <section className={styles.channel} aria-labelledby={`${baseId}-title`}>
        <div className={styles.channelHead}>
          <div className={styles.channelTitle}>
            <Badge tone={warningChannel ? "warn" : "bad"}>
              {warningChannel ? "WARNING" : "CRITICAL"}
            </Badge>
            <h2 id={`${baseId}-title`}>
              <HoverDetails
                name={warningChannel ? "Warning channel" : "Critical channel"}
                panelClassName={styles.helpPanel}
                label={warningChannel ? "Warning channel" : "Critical channel"}
              >
                <p className={styles.helpText}>{channelDescription(channel)}</p>
              </HoverDetails>
            </h2>
          </div>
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
        </div>

        <div className={styles.fieldRow}>
          <div className={styles.fieldLabel}>
            <HoverDetails
              name="About bot token"
              panelClassName={styles.helpPanel}
              label={<span>Bot token</span>}
            >
              <p className={styles.helpText}>{TOKEN_HINT}</p>
            </HoverDetails>
          </div>
          <div className={styles.fieldBody}>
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
                      [field]:
                        tokenError(form.tokenInput, form.enabled && !configured) ?? undefined,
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
            <span id={tokenHintId} className={shared.srOnly}>
              {TOKEN_HINT}
            </span>
            {fieldErrors[field] ? (
              <p id={tokenErrorId} className={styles.fieldError} role="alert">
                {fieldErrors[field]}
              </p>
            ) : null}
          </div>
        </div>

        <div className={styles.fieldRow}>
          <div className={styles.fieldLabel}>
            <HoverDetails
              name="About chat ID"
              panelClassName={styles.helpPanel}
              label={<span>Chat ID</span>}
            >
              <p className={styles.helpText}>{CHAT_HINT}</p>
            </HoverDetails>
          </div>
          <div className={styles.fieldBody}>
            <TextInput
              id={`${baseId}-chat`}
              ref={warningChannel ? warningChatRef : criticalChatRef}
              value={form.chatId}
              disabled={busy}
              autoComplete="off"
              aria-label="Chat ID"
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
            <span id={chatHintId} className={shared.srOnly}>
              {CHAT_HINT}
            </span>
            {fieldErrors[chatField] ? (
              <p id={chatErrorId} className={styles.fieldError} role="alert">
                {fieldErrors[chatField]}
              </p>
            ) : null}
          </div>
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

  return (
    <form
      className={`${shared.form} ${styles.configForm}`}
      onSubmit={(event) => void onSubmit(event)}
      noValidate
    >
      {renderChannel("warning")}
      {renderChannel("critical")}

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
          Save channels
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
