import { useEffect, useRef, useState, type ReactNode } from "react";
import { tr, localizeMessage } from "../i18n";
import type { Session } from "../types/keyboard";

function TransferDialog({
  title,
  busy = false,
  onClose,
  children,
}: {
  title: string;
  busy?: boolean;
  onClose: () => void;
  children: ReactNode;
}) {
  const panel = useRef<HTMLElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null;
    heading.current?.focus();
    return () => previous?.focus();
  }, []);
  return (
    <div className="modal-backdrop">
      <section
        className="modal-card"
        role="dialog"
        aria-modal="true"
        aria-label={title}
        ref={panel}
        onKeyDown={(event) => {
          if (event.key === "Escape" && !busy) {
            event.preventDefault();
            event.stopPropagation();
            onClose();
          }
          if (event.key === "Tab") {
            const controls = Array.from(
              panel.current?.querySelectorAll<HTMLElement>(
                'button:not(:disabled), input:not([type="radio"]):not(:disabled), input[type="radio"]:checked:not(:disabled)',
              ) ?? [],
            );
            controls.sort((a, b) =>
              a === b
                ? 0
                : a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING
                  ? -1
                  : 1,
            );
            const first = controls[0],
              last = controls[controls.length - 1];
            if (!first) {
              event.preventDefault();
              return;
            }
            if (
              event.shiftKey &&
              (document.activeElement === first || document.activeElement === heading.current)
            ) {
              event.preventDefault();
              last?.focus();
            } else if (!event.shiftKey && document.activeElement === last) {
              event.preventDefault();
              first.focus();
            }
          }
        }}
      >
        <h2 tabIndex={-1} ref={heading}>
          {title}
        </h2>
        {children}
      </section>
    </div>
  );
}

export function ExportDialog({
  busy,
  error,
  onClose,
  onExport,
}: {
  busy: boolean;
  error: string;
  onClose: () => void;
  onExport: (complete: boolean) => Promise<void>;
}) {
  const [format, setFormat] = useState("complete");
  return (
    <TransferDialog title={tr("Export configuration")} busy={busy} onClose={onClose}>
      <p className="hint mt-3">{tr("Choose what to export from the current configuration.")}</p>
      <fieldset className="export-options mt-3" disabled={busy}>
        <legend className="sr-only">{tr("Export format")}</legend>
        <label className="resource-card export-option">
          <input
            type="radio"
            name="export-format"
            aria-label={tr("ZMK keymap (.keymap)")}
            checked={format === "keymap"}
            onChange={() => setFormat("keymap")}
          />
          <span>
            <strong>{tr("ZMK keymap (.keymap)")}</strong>
            <span className="hint">
              {tr(
                "Keyboard layout and firmware configuration. Creates a .keymap and its required companion files. Application preferences are excluded.",
              )}
            </span>
          </span>
        </label>
        <label className="resource-card export-option">
          <input
            type="radio"
            name="export-format"
            aria-label={tr("Complete settings (.zip)")}
            checked={format === "complete"}
            onChange={() => setFormat("complete")}
          />
          <span>
            <strong>{tr("Complete settings (.zip)")}</strong>
            <span className="hint">
              {tr(
                "One ZIP with your layout, firmware configuration and application preferences, including the compiler choice. Excludes compiled firmware, caches and downloaded tools.",
              )}
            </span>
          </span>
        </label>
      </fieldset>
      {error && (
        <p className="notice error" role="alert">
          {localizeMessage(error)}
        </p>
      )}
      <div className="modal-actions">
        <button className="btn" disabled={busy} onClick={onClose}>
          {tr("Cancel")}
        </button>
        <button
          className="btn primary"
          disabled={busy}
          onClick={() => void onExport(format === "complete")}
        >
          {tr("Export")}
        </button>
      </div>
    </TransferDialog>
  );
}

export function ImportWarningsDialog({
  warnings,
  onClose,
}: {
  warnings: string[];
  onClose: () => void;
}) {
  return (
    <TransferDialog title={tr("Some settings were skipped.")} onClose={onClose}>
      <p className="hint mt-3">
        {tr("Compatible settings were imported. The following items were kept unchanged:")}
      </p>
      <ul className="import-warning-list">
        {warnings.map((warning, index) => (
          <li key={index}>{localizeMessage(warning)}</li>
        ))}
      </ul>
      <div className="modal-actions">
        <button className="btn primary" onClick={onClose}>
          {tr("Close")}
        </button>
      </div>
    </TransferDialog>
  );
}

export function KeymapImportDialog({
  session,
  hasUnsavedChanges,
  busy,
  onClose,
  onImport,
}: {
  session: Session;
  hasUnsavedChanges: boolean;
  busy: boolean;
  onClose: () => void;
  onImport: () => Promise<void>;
}) {
  const layout = session.project.layout;
  const variant = session.plugin.variants.find((v) => v.id === session.project.variantId);
  return (
    <TransferDialog title={tr("Import keymap?")} busy={busy} onClose={onClose}>
      <p className="hint mt-3">
        {tr(
          "This imports the keyboard layout and firmware configuration. Application preferences stay unchanged.",
        )}
      </p>
      <dl className="import-summary">
        <div>
          <dt>{tr("Keyboard")}</dt>
          <dd>{tr(session.plugin.name)}</dd>
        </div>
        <div>
          <dt>{tr("Hardware variant")}</dt>
          <dd>{tr(variant?.name ?? session.project.variantId)}</dd>
        </div>
        <div>
          <dt>{tr("Layers")}</dt>
          <dd>{layout.layers.length}</dd>
        </div>
        <div>
          <dt>Macros</dt>
          <dd>{layout.macros?.length ?? 0}</dd>
        </div>
        <div>
          <dt>Combos</dt>
          <dd>{layout.combos?.length ?? 0}</dd>
        </div>
        <div>
          <dt>{tr("Behaviors")}</dt>
          <dd>{layout.behaviors?.length ?? 0}</dd>
        </div>
      </dl>
      {hasUnsavedChanges && (
        <p className="import-save-reminder">
          {tr(
            "You have unsaved edits. They will be replaced in the editor; Discard changes can restore the project that is open now.",
          )}
        </p>
      )}
      <p className="import-save-reminder">
        <strong>{tr("You must save after importing.")}</strong>{" "}
        {tr(
          "The imported layout stays pending until you choose Save. Until you save, Discard changes restores the previous project.",
        )}
      </p>
      <div className="modal-actions">
        <button className="btn" disabled={busy} onClick={onClose}>
          {tr("Cancel")}
        </button>
        <button className="btn primary" disabled={busy} onClick={() => void onImport()}>
          {tr("Import keymap")}
        </button>
      </div>
    </TransferDialog>
  );
}
