import { Keyboard, Usb, RotateCcw, LockKeyhole, Check, ArrowRight } from "lucide-react";
import { tr } from "../i18n";
import type { FlashPlan } from "../types/keyboard";

export function FlashTopology({
  plan,
  busy,
  resetting,
  sequential = false,
  onDeclare,
  onExternal,
  onPhase,
  onUndoSetup,
}: {
  plan: FlashPlan;
  busy: boolean;
  resetting: boolean;
  sequential?: boolean;
  onDeclare: (variantId: string) => void;
  onExternal: () => void;
  onPhase: (reset: boolean) => void;
  onUndoSetup: () => void;
}) {
  if (!plan.supported) return null;
  if (plan.needsSetup)
    return (
      <section className="flash-topology-setup flash-topology-choice">
        <h3>{tr("Which setup is installed on your keyboard now?")}</h3>
        <p>
          {tr(
            "The app cannot read installed roles from the bootloader drive. Select the setup currently installed, not the one you want to install. Future changes made through this app are tracked automatically.",
          )}
        </p>
        <div className="flash-targets">
          {plan.options.map((option) => (
            <button
              className="btn flash-target"
              key={option.variantId}
              disabled={busy}
              title={option.name}
              aria-label={
                tr(option.dongle ? "USB dongle is central" : "A keyboard half is central") +
                (plan.options.filter((o) => o.dongle === option.dongle).length > 1
                  ? ` — ${tr(option.name)}`
                  : "")
              }
              onClick={() => onDeclare(option.variantId)}
            >
              {option.dongle ? <Usb size={28} /> : <Keyboard size={28} />}
              <span>
                {tr(option.dongle ? "USB dongle is central" : "A keyboard half is central")}
              </span>
              <small>{tr(option.name)}</small>
            </button>
          ))}
        </div>
        <button className="btn mt-3" disabled={busy} onClick={() => onDeclare("")}>
          {tr("I'm not sure — guide me through a full reset")}
        </button>
      </section>
    );
  return (
    <>
      {plan.canUndoSetup && (
        <div className="flash-setup-back">
          <button className="btn" disabled={busy} onClick={onUndoSetup}>
            <RotateCcw size={18} aria-hidden="true" />
            {tr("Undo setup choice")}
          </button>
          <p className="hint">
            {tr("No firmware has been sent since this choice. You can go back and correct it.")}
          </p>
        </div>
      )}
      <div className="flash-topology-setup">
        {plan.required && (
          <div className="notice flash-transfer-status" role="note">
            <strong>
              {tr(
                sequential
                  ? plan.from && plan.from !== plan.to
                    ? "The architecture changed. Pairing reset is needed on every device."
                    : "Pairing reset is needed for this installation."
                  : "Pairing reset is required before keyboard firmware.",
              )}
            </strong>
            {sequential && (
              <p>
                {tr(
                  "Cleanup and firmware installation run together for each device. You may skip cleanup after acknowledging the pairing warning.",
                )}
              </p>
            )}
            <details>
              <summary>{tr("Setup details")}</summary>
              <p>{tr("Changing the central requires new Bluetooth pairings on every device.")}</p>
              <p>
                {tr(
                  "Reset clears stored Bluetooth and Studio settings. Your saved project is kept.",
                )}
              </p>
              {plan.from && <p>{tr("Installed setup: {0}", tr(plan.from))}</p>}
              <p>{tr("New setup: {0}", tr(plan.to))}</p>
              {plan.resetDevices.some((d) => d.retired) && (
                <p>
                  {tr(
                    "Reset the retired dongle too, then disconnect it. Only the keyboard halves receive the final firmware for this setup.",
                  )}
                </p>
              )}
              {plan.resetDevices.some((d) => d.retired) && (
                <p>
                  {tr(
                    "For devices absent from the new setup, you may skip cleanup after acknowledging the reuse warning.",
                  )}
                </p>
              )}
            </details>
          </div>
        )}
        {plan.needsRebuild && (
          <p className="notice error" role="alert">
            {tr(
              "This build lacks reset firmware for an affected controller. Select a compatible current profile and rebuild before changing the topology.",
            )}
          </p>
        )}
        {plan.required && !sequential && (
          <ol className="flash-topology-phases" aria-label={tr("Topology migration steps")}>
            <li
              className={resetting ? "current" : ""}
              aria-current={resetting ? "step" : undefined}
            >
              <button
                className={`btn ${resetting ? "primary" : ""}`}
                disabled={busy || plan.needsRebuild}
                onClick={() => onPhase(true)}
              >
                {plan.canFlash ? <Check size={18} /> : <RotateCcw size={18} />}
                {tr("1. Reset every device")}
              </button>
            </li>
            <li
              className={!resetting ? "current" : ""}
              aria-current={!resetting ? "step" : undefined}
            >
              <button
                className={`btn ${!resetting ? "primary" : ""}`}
                disabled={busy || !plan.canFlash}
                onClick={() => onPhase(false)}
              >
                {plan.canFlash ? <ArrowRight size={18} /> : <LockKeyhole size={18} />}{" "}
                {tr("2. Install keyboard firmware")}
              </button>
            </li>
          </ol>
        )}
        {!plan.required && (
          <details className="flash-recovery">
            <summary>{tr("Changed controllers or flashed outside the app?")}</summary>
            <p className="hint">
              {tr(
                "Tell the app so it can guide you through pairing cleanup and firmware installation for your current setup.",
              )}
            </p>
            <button className="btn" disabled={busy} onClick={onExternal}>
              {tr("I flashed outside the app or changed controllers")}
            </button>
          </details>
        )}
      </div>
    </>
  );
}
