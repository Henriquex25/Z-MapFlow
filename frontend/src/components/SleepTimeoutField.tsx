import { useEffect, useRef, useState } from "react";
import { localizeMessage, tr, useLocale } from "../i18n";
import { api } from "../services/api";
import { useKeyboardStore } from "../store/useKeyboardStore";
import { useDraftError } from "../utils/useDraftError";
import { setTargetFlag, targetOnlyFlag } from "../utils/targetSettings";
import type { Project } from "../types/keyboard";

let requestSequence = 0;
const latestRequests = new Map<string, number>();

export function SleepTimeoutField({
  targetId,
  halves = false,
}: {
  targetId?: string;
  halves?: boolean;
}) {
  useLocale();
  const validationKey = `pending:sleep-timeout${targetId ? `:${targetId}` : ""}`;
  const readValue = (project: Project | null) =>
    targetId && project
      ? Number(targetOnlyFlag(project, targetId, "CONFIG_ZMK_IDLE_SLEEP_TIMEOUT", "3600000"))
      : (project?.options.sleepTimeoutMs ?? 900000);
  const value = useKeyboardStore((s) => readValue(s.project));
  const initial = useKeyboardStore((s) => s.initialProject);
  const variantId = useKeyboardStore((s) => s.project?.variantId);
  const [draft, setDraft] = useState(String(value / 60000));
  const [error, setError] = useState("");
  const pending = useKeyboardStore((s) => !!s.draftErrors[validationKey]);
  const mounted = useRef(true);
  const awaiting = useRef(false);
  useDraftError(localizeMessage(error));
  useEffect(() => {
    setDraft(String(value / 60000));
    setError("");
  }, [value, initial]);
  useEffect(() => {
    if (!pending && awaiting.current) {
      awaiting.current = false;
      setDraft(String(value / 60000));
      setError("");
    }
  }, [pending, value]);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  async function change(text: string) {
    const current = ++requestSequence;
    latestRequests.set(validationKey, current);
    setDraft(text);
    awaiting.current = false;
    useKeyboardStore.getState().setDraftError(validationKey, "");
    const minutes = Number(text);
    if (!text.trim() || !Number.isFinite(minutes) || minutes < 1 / 60 || minutes > 1440) {
      setError("Use a sleep timeout between 1 second and 24 hours.");
      return;
    }
    setError("");
    // Keep saving blocked even if the user switches tabs before Go responds.
    // Import/discard clear this marker, cancelling the pending edit as well.
    awaiting.current = true;
    useKeyboardStore.getState().setDraftError(validationKey, tr("Checking sleep timeout…"));
    try {
      const milliseconds = await api.sleepTimeoutMilliseconds(minutes);
      const state = useKeyboardStore.getState();
      if (
        current !== latestRequests.get(validationKey) ||
        !state.draftErrors[validationKey] ||
        state.initialProject !== initial ||
        (targetId && state.project?.variantId !== variantId) ||
        readValue(state.project) !== value
      ) {
        if (current === latestRequests.get(validationKey) && mounted.current) {
          awaiting.current = false;
          setDraft(String(readValue(state.project) / 60000));
        }
        return;
      }
      awaiting.current = false;
      state.edit((p) => {
        if (targetId)
          setTargetFlag(p, targetId, "CONFIG_ZMK_IDLE_SLEEP_TIMEOUT", String(milliseconds));
        else p.options.sleepTimeoutMs = milliseconds;
      });
    } catch (e) {
      const state = useKeyboardStore.getState();
      if (
        current === latestRequests.get(validationKey) &&
        state.draftErrors[validationKey] &&
        state.initialProject === initial &&
        (!targetId || state.project?.variantId === variantId)
      ) {
        awaiting.current = false;
        const message = e instanceof Error ? e.message : String(e);
        if (mounted.current) setError(message);
        else useKeyboardStore.setState({ error: message });
      }
    } finally {
      if (current === latestRequests.get(validationKey))
        useKeyboardStore.getState().setDraftError(validationKey, "");
    }
  }
  return (
    <label className="form-label">
      {tr(
        targetId
          ? "Dongle sleep timeout (minutes)"
          : halves
            ? "Half sleep timeout (minutes)"
            : "Sleep timeout (minutes)",
      )}
      <input
        className={`field w-28${error ? " invalid-field" : ""}`}
        type="number"
        min={1 / 60}
        max={1440}
        step="any"
        value={draft}
        aria-invalid={!!error}
        aria-busy={pending}
        onChange={(e) => void change(e.target.value)}
      />
      {error && (
        <span className="binding-error" role="alert">
          {localizeMessage(error)}
        </span>
      )}
    </label>
  );
}
