import { useEffect, useState } from "react";
import { api } from "../services/api";
import { useKeyboardStore } from "../store/useKeyboardStore";
import type { CompilationState } from "../types/keyboard";
import { localizeMessage, tr, useLocale } from "../i18n";

import { HelpTip } from "./HelpTip";
import { formatBytes, preparationLabel } from "../utils/compiler";

export function CompilationSettings() {
  useLocale();
  const project = useKeyboardStore((s) => s.project);
  const [state, setState] = useState<CompilationState | null>(null);
  const [error, setError] = useState("");
  const [loadError, setLoadError] = useState("");
  const [pending, setPending] = useState(false);
  const [confirm, setConfirm] = useState<string | null>(null);
  useEffect(() => {
    let alive = true,
      polling = false;
    const poll = async () => {
      const p = useKeyboardStore.getState().project;
      if (!p || polling) return;
      polling = true;
      try {
        const next = await api.compilationStatus(p);
        if (alive) {
          setState(next);
          setLoadError("");
        }
      } catch (e) {
        if (alive) setLoadError(String(e));
      } finally {
        polling = false;
      }
    };
    setState(null);
    setError("");
    setLoadError("");
    void poll();
    const timer = setInterval(poll, 750);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [project?.pluginId, project?.variantId]);
  const run = async (fn: () => Promise<unknown>) => {
    setPending(true);
    setError("");
    try {
      await fn();
      const p = useKeyboardStore.getState().project;
      if (p) setState(await api.compilationStatus(p));
    } catch (e) {
      setError(String(e));
    } finally {
      setPending(false);
    }
  };
  const action = (name: string, folder = false) => {
    if (project) void run(() => api.environmentAction(name, project, folder));
  };
  const pack = state?.package;
  const installed = state?.store.profiles?.find((p) => p.id === pack?.id);
  const busy = pending || !!state?.busy;
  const incompatiblePreference = state?.provider === "native" && !!state.unsupported;
  const progress = state?.operation.progress;
  const toolBytes = state?.store.components?.reduce((total, c) => total + c.unpackedBytes, 0) ?? 0;
  return (
    <section className="resource-card compilation-settings" aria-labelledby="compiler-title">
      <h3 id="compiler-title" tabIndex={-1}>
        {tr("Firmware compiler")}
      </h3>
      <label className="form-label">
        {tr("Build method")}
        <select
          className="field"
          disabled={!state || busy}
          aria-describedby={state?.unsupported ? "compiler-unavailable-reason" : undefined}
          aria-invalid={incompatiblePreference || undefined}
          value={incompatiblePreference ? "" : (state?.provider ?? "docker")}
          onChange={(e) => {
            const provider = e.target.value;
            if (project) void run(() => api.setCompilationProvider(provider, project));
          }}
        >
          {incompatiblePreference && (
            <option value="" disabled>
              {tr("Choose a compatible build method")}
            </option>
          )}
          <option value="docker">Docker</option>
          <option value="native" disabled={!!state?.unsupported}>
            {tr("Integrated (experimental)")}
          </option>
        </select>
      </label>
      {state?.unsupported && (
        <p className="notice" id="compiler-unavailable-reason" role="status">
          {localizeMessage(state.unsupported)}
        </p>
      )}
      {state?.provider === "native" && pack && (
        <div className="compiler-environment">
          <p className="notice">
            {tr("Experimental compiler. Docker is recommended for broader compatibility.")}
          </p>
          <strong className="compiler-status" role="status">
            <span
              className={`status-dot ${installed?.state === "ready" ? "success" : "idle"}`}
              aria-hidden="true"
            />
            {installed
              ? tr(installed.state === "ready" ? "Compiler installed" : "Compiler needs repair")
              : tr("Compiler not installed")}
          </strong>
          <dl className="compiler-metrics">
            {!installed && (
              <>
                <div>
                  <dt>{tr("Initial download")}</dt>
                  <dd>{formatBytes(pack.downloadBytes)}</dd>
                </div>
                <div>
                  <dt>
                    {tr("Space for tools")}{" "}
                    <HelpTip text={tr("Build files need additional disk space.")} />
                  </dt>
                  <dd>~{formatBytes(pack.unpackedBytes)}</dd>
                </div>
              </>
            )}
            {(installed || toolBytes > 0) && (
              <div>
                <dt>{tr("Tools on disk")}</dt>
                <dd>{formatBytes(toolBytes)}</dd>
              </div>
            )}
            {(installed || state.store.cacheBytes > 0) && (
              <div>
                <dt>{tr("Build cache")}</dt>
                <dd>{formatBytes(state.store.cacheBytes)}</dd>
              </div>
            )}
          </dl>
          {!pack.published && !installed && (
            <p className="notice">
              {tr(
                "Automatic download is not available in this prototype. Use local packages to test.",
              )}
            </p>
          )}
          <div className="compiler-actions">
            {pack.published ? (
              <button
                className="btn primary"
                disabled={busy}
                onClick={() => action(installed ? "repair" : "install")}
              >
                {tr(installed ? "Repair compiler" : "Download and prepare")}
              </button>
            ) : (
              <button
                className={`btn ${!installed ? "primary" : ""}`}
                disabled={busy}
                onClick={() => action(installed ? "repair" : "install", true)}
              >
                {tr("Install local packages")}
              </button>
            )}
            <button className="btn" disabled={busy || !installed} onClick={() => action("verify")}>
              {tr("Verify compiler")}
            </button>
            <button
              className="btn"
              disabled={
                busy || (!installed && !state.store.cacheBytes && !state.store.pendingWorkspaces)
              }
              onClick={() => setConfirm("clear-cache")}
            >
              {tr("Clear build cache")}
            </button>
            <button
              className="btn danger"
              disabled={busy || (!installed && !state.store.components?.length)}
              onClick={() => setConfirm("remove")}
            >
              {tr("Remove compiler")}
            </button>
          </div>
          <details className="compiler-details">
            <summary>{tr("Compiler details")}</summary>
            <div className="compiler-details-content">
              <p className="hint">
                {tr("The app manages the installation folder. Packages are reused offline.")}
              </p>
              {!pack.published && (
                <p className="hint">
                  {tr("Manual package selection is only needed for this prototype.")}
                </p>
              )}
              <dl className="compiler-identity">
                <div>
                  <dt>ZMK</dt>
                  <dd>{pack.zmkRevision}</dd>
                </div>
                <div>
                  <dt>{tr("Environment")}</dt>
                  <dd>{pack.id}</dd>
                </div>
                <div>
                  <dt>{tr("Toolchain")}</dt>
                  <dd>{pack.toolchainId}</dd>
                </div>
              </dl>
            </div>
          </details>
          {!!state.store.pendingWorkspaces && (
            <p className="hint">
              {tr(
                "Some temporary workspaces could not be removed. They will be checked again on the next operation.",
              )}
            </p>
          )}
        </div>
      )}
      {state?.operation.status === "running" && (
        <div className="compiler-progress" role="status">
          <p>
            {preparationLabel(progress?.stage ?? "")}{" "}
            {progress?.component && `· ${progress.component}`}
          </p>
          <progress
            className="compiler-preparation-progress"
            aria-label={tr("Environment preparation")}
            {...(progress && progress.total > 0
              ? { value: progress.bytes, max: progress.total }
              : {})}
          />
          {progress && progress.total > 0 && (
            <span className="hint">
              {" "}
              {formatBytes(progress.bytes)} / {formatBytes(progress.total)}
            </span>
          )}
          {state.operation.action !== "remove" && state.operation.action !== "clear-cache" && (
            <button
              className="btn ml-3"
              disabled={pending}
              onClick={() => void run(() => api.cancelEnvironmentAction())}
            >
              {tr("Cancel")}
            </button>
          )}
        </div>
      )}
      {state?.operation.status === "success" && (
        <p className="hint" role="status">
          {tr("Environment operation completed.")}
        </p>
      )}
      {state?.operation.error && (
        <p className="text-rose-300" role="alert">
          {localizeMessage(state.operation.error)}
        </p>
      )}
      {(error || loadError) && (
        <p className="text-rose-300" role="alert">
          {localizeMessage(error || loadError)}
        </p>
      )}
      {confirm && (
        <div className="modal-backdrop">
          <section
            className="modal-card small"
            role="dialog"
            aria-modal="true"
            aria-labelledby="compiler-confirm-title"
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                e.stopPropagation();
                setConfirm(null);
              }
            }}
          >
            <h3 id="compiler-confirm-title">
              {tr(confirm === "remove" ? "Remove compiler?" : "Clear build cache?")}
            </h3>
            <p>
              {tr(
                confirm === "remove"
                  ? "The selected environment and unused tools will be removed. Your projects and firmware history are kept. Reinstall the compiler before building again."
                  : "Working files will be removed. Installed tools, projects and firmware history are kept. The next build will prepare its cache again.",
              )}
            </p>
            <div className="flex gap-3 mt-4">
              <button className="btn" autoFocus onClick={() => setConfirm(null)}>
                {tr("Cancel")}
              </button>
              <button
                className="btn danger"
                onClick={() => {
                  const name = confirm;
                  setConfirm(null);
                  action(name);
                }}
              >
                {tr(confirm === "remove" ? "Remove compiler" : "Clear build cache")}
              </button>
            </div>
          </section>
        </div>
      )}
    </section>
  );
}
