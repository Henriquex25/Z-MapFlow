import { useEffect, useRef, useState } from "react";
import {
  ArrowDownToLine,
  ArrowLeft,
  ArrowRight,
  Cable,
  Check,
  CircleCheck,
  CircleX,
  FolderOpen,
  HardDrive,
  Info,
  Keyboard,
  LoaderCircle,
  RotateCcw,
  TriangleAlert,
  Usb,
} from "lucide-react";
import { localizeMessage, tr, useLocale } from "../i18n";
import type { Build, Plugin, Volume, FlashPlan } from "../types/keyboard";
import { SkipCleanupDialog } from "./SkipCleanupDialog";
import { DeviceFlashStatus } from "./DeviceFlashStatus";
import { FlashGuidance } from "./FlashGuidance";
import { FlashTopology } from "./FlashTopology";
import { api, type FlashProgress } from "../services/api";
import { watchBootloaderReturn } from "../services/bootloaderReturn";
import { BuildEnvironment } from "./BuildEnvironment";

type Step = 0 | 1 | 2 | 3;
const untrackedPlan: FlashPlan = {
  supported: false,
  needsSetup: false,
  required: false,
  canFlash: true,
  needsRebuild: false,
  from: "",
  to: "",
  options: [],
  resetDevices: [],
  resetDone: {},
  firmwareDone: {},
};

export function FlashModal({
  build,
  plugin,
  onClose,
}: {
  build: Build;
  plugin: Plugin;
  onClose: () => void;
}) {
  useLocale();
  const variant = plugin.variants.find((v) => v.id === build.variantId)!;
  const available = variant.targets.filter((t) => build.artifacts.some((a) => a.targetId === t.id));
  const resetTargets = available.filter((t) => t.kind === "settings-reset");
  const firmwareTargets = available.filter((t) => t.kind !== "settings-reset");
  const [resetting, setResetting] = useState(false);
  const sequential = !!build.resetBootloader;
  const tracking = variant.features?.includes("pairing-migration") ?? false;
  const [plan, setPlan] = useState<FlashPlan | null>(tracking ? null : untrackedPlan);
  const [planError, setPlanError] = useState("");
  const [setupError, setSetupError] = useState("");
  const [skipDevice, setSkipDevice] = useState("");
  const [skipError, setSkipError] = useState("");
  const [configuring, setConfiguring] = useState(false);
  const [skippedThisRun, setSkippedThisRun] = useState<string[]>([]);
  const [lastDone, setLastDone] = useState("");
  const [receipt, setReceipt] = useState("");
  const targets = resetting && plan?.supported ? plan.resetDevices : firmwareTargets;
  const hasDongle = targets.some((t) => t.kind === "dongle");
  const [step, setStep] = useState<Step>(0);
  const heading = useRef<HTMLHeadingElement>(null);
  const operationAlive = useRef(true);
  const activeWatcher = useRef<ReturnType<typeof watchBootloaderReturn> | null>(null);
  useEffect(() => {
    operationAlive.current = true;
    return () => {
      operationAlive.current = false;
      activeWatcher.current?.cancel();
    };
  }, []);
  const [volumes, setVolumes] = useState<Volume[]>([]);
  const [volume, setVolume] = useState("");
  const [manualVolume, setManualVolume] = useState<Volume | null>(null);
  const [target, setTarget] = useState("");
  const resetDevice = plan?.resetDevices.find((d) => d.id === target);
  const resetController = resetDevice
    ? resetDevice.controller
    : firmwareTargets.find((t) => t.id === target)?.controller;
  const resetTarget = resetTargets.find((t) =>
    resetController ? t.controller === resetController : !t.controller,
  );
  const [firmwareCompleted, setFirmwareCompleted] = useState<
    Record<string, "sent" | "confirmed" | "skipped">
  >({});
  const [resetCompleted, setResetCompleted] = useState<
    Record<string, "sent" | "confirmed" | "skipped">
  >({});
  const combined = sequential && resetting;
  const needsReset = resetting && (!sequential || !resetCompleted[target]);
  const completed = combined
    ? Object.fromEntries(
        targets
          .map((t) => [
            t.id,
            "retired" in t && t.retired ? resetCompleted[t.id] : firmwareCompleted[t.id],
          ])
          .filter(([, status]) => status),
      )
    : resetting
      ? resetCompleted
      : firmwareCompleted;
  const setCompleted = resetting ? setResetCompleted : setFirmwareCompleted;
  const [notice, setNotice] = useState<{
    target: string;
    confirmed: boolean;
    restartOnly?: boolean;
    reset?: boolean;
  } | null>(null);
  const resetResult = resetting && (!sequential || !!notice?.reset || !!plan?.pending?.reset);
  const [unconfirmed, setUnconfirmed] = useState<{ target: string; detail: string } | null>(null);
  const [error, setError] = useState("");
  const [scanError, setScanError] = useState("");
  const [sequenceStage, setSequenceStage] = useState("");
  const [busy, setBusy] = useState(false);
  const [transfer, setTransfer] = useState<(FlashProgress & { changedAt: number }) | null>(null);
  const [now, setNow] = useState(Date.now());
  const [selecting, setSelecting] = useState(false);
  const [scanKey, setScanKey] = useState(0);
  const locked = busy || selecting || configuring || !plan;
  const targetName = (id: string) =>
    tr(
      [
        ...targets,
        ...(plan?.resetDevices ?? []),
        ...plugin.variants.flatMap((v) => v.targets),
      ].find((t) => t.id === id)?.name ?? id,
    );
  const resultKind = unconfirmed ? "unconfirmed" : notice ? "sent" : "error";
  const sendIssue = step === 3 ? (unconfirmed ? "unconfirmed" : error ? "failed" : "") : "";
  const allSent = targets.length > 0 && targets.every((t) => completed[t.id]);
  const applyPlan = (next: FlashPlan) => {
    setPlan(next);
    if (next.supported) {
      setResetCompleted(next.resetDone as Record<string, "sent" | "confirmed" | "skipped">);
      setFirmwareCompleted(next.firmwareDone as Record<string, "sent" | "confirmed" | "skipped">);
    }
  };
  useEffect(() => {
    if (!tracking) return;
    let alive = true;
    api
      .getFlashPlan(build.id)
      .then((next) => {
        if (!alive) return;
        applyPlan(next);
        setResetting(
          sequential
            ? next.mode === "cleanup" || (!next.mode && !!next.migration)
            : next.required && !next.canFlash,
        );
        if (!sequential && next.pending) {
          setResetting(next.pending.reset);
          setTarget(next.pending.deviceId);
          setReceipt(next.pending.receiptId);
          if (next.pending.status === "unconfirmed")
            setUnconfirmed({ target: next.pending.deviceId, detail: next.pending.detail });
          else setNotice({ target: next.pending.deviceId, confirmed: false });
          setStep(3);
        }
      })
      .catch((e) => {
        if (alive) setPlanError(String(e));
      });
    return () => {
      alive = false;
    };
  }, [build.id, tracking]);
  useEffect(() => {
    if (!busy) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [busy]);
  const stalled = busy && transfer && now - transfer.changedAt >= 30000;
  const phaseLabels = {
    checking: "Checking the bootloader drive…",
    opening: "Opening the firmware file on the drive…",
    copying: "Copying firmware to the operating system…",
    syncing: "Waiting for the final USB write…",
    closing: "Closing the firmware file…",
  };

  useEffect(() => {
    heading.current?.focus({ preventScroll: true });
  }, [step, step === 3 ? resultKind : ""]);
  useEffect(() => {
    if (locked || (step !== 1 && step !== 2)) return;
    let alive = true;
    let pending = false;
    const scan = async () => {
      if (pending) return;
      pending = true;
      try {
        const found = await api.volumes(build.id);
        if (!alive) return;
        const available =
          manualVolume && !found.some((v) => v.path === manualVolume.path)
            ? [...found, manualVolume]
            : found;
        setVolumes(available);
        setScanError("");
        setVolume((current) =>
          available.some((v) => v.path === current)
            ? current
            : available.length === 1
              ? available[0].path
              : "",
        );
      } catch (e) {
        if (alive) setScanError(String(e));
      } finally {
        pending = false;
      }
    };
    void scan();
    const timer = setInterval(scan, 2000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [build.id, locked, manualVolume, scanKey, step]);
  useEffect(() => {
    if (step === 2 && !volume && !locked) setStep(1);
  }, [step, volume, locked]);
  useEffect(() => {
    const close = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !busy && !selecting && !configuring) onClose();
    };
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [locked, onClose]);

  const clearVolume = () => {
    setVolume("");
    setManualVolume(null);
    setVolumes([]);
    setScanError("");
    setScanKey((v) => v + 1);
  };
  const manual = async () => {
    setSelecting(true);
    setError("");
    try {
      const v = await api.selectVolume(build.id);
      if (v.path) {
        setManualVolume(v);
        setVolumes((old) => [v, ...old.filter((item) => item.path !== v.path)]);
        setVolume(v.path);
      }
    } catch (e) {
      setError(String(e));
    } finally {
      setSelecting(false);
    }
  };
  const send = async () => {
    if (step !== 2 || !target || !volume || locked) return;
    if (plan?.supported && !resetting && !plan.canFlash && !(sequential && plan.resetDone[target]))
      return;
    if (needsReset && !resetTarget) return;
    if (combined && resetDevice?.retired && resetCompleted[target]) return;
    if (sequential && needsReset && volumes.length !== 1) {
      setScanError(
        tr("Connect only the selected device by USB before starting cleanup and installation."),
      );
      return;
    }
    setBusy(true);
    let readyForFinal = false;
    let finishedDevice = false;
    let artifactTarget = needsReset && resetTarget ? resetTarget.id : target;
    const selected = volumes.find((v) => v.path === volume);
    const watcher =
      sequential && needsReset && selected
        ? watchBootloaderReturn(selected, () => api.volumes(build.id))
        : null;
    activeWatcher.current = watcher;
    setSequenceStage(needsReset && sequential ? "Clearing pairing settings…" : "");
    setNow(Date.now());
    setTransfer({
      buildId: build.id,
      targetId: artifactTarget,
      stage: "checking",
      written: 0,
      total: 0,
      changedAt: Date.now(),
    });
    let unsubscribe = () => {};
    setError("");
    setNotice(null);
    setUnconfirmed(null);
    (combined && !needsReset ? setFirmwareCompleted : setCompleted)((old) =>
      Object.fromEntries(Object.entries(old).filter(([id]) => id !== target)),
    );
    try {
      unsubscribe = api.onFlashProgress((progress) => {
        if (progress.buildId !== build.id || progress.targetId !== artifactTarget) return;
        setTransfer({ ...progress, changedAt: Date.now() });
      });
      const result = plan?.supported
        ? await api.flashDevice(build.id, target, volume, needsReset)
        : await api.flash(build.id, artifactTarget, volume);
      if (!operationAlive.current) return;
      setReceipt(result.receiptId ?? "");
      if (watcher && (result.status === "sent" || result.status === "unconfirmed")) {
        setSequenceStage("Waiting for automatic bootloader return…");
        const returned = await watcher.returned;
        if (!operationAlive.current) return;
        if (!returned) {
          setUnconfirmed({ target, detail: result.detail });
          setError(
            tr(
              "Automatic bootloader return was not identified. Check the connected device before continuing. The final firmware has not been sent.",
            ),
          );
          applyPlan(await api.getFlashPlan(build.id));
          return;
        }
        const acknowledged = await api.acknowledgeBootloaderReturn(
          build.id,
          result.receiptId ?? "",
        );
        if (!operationAlive.current) return;
        applyPlan(acknowledged);
        if (!resetDevice?.retired) {
          setVolumes([returned]);
          setVolume(returned.path);
          setManualVolume(null);
          readyForFinal = true;
          return;
        } else {
          applyPlan(await api.getFlashPlan(build.id));
          finishedDevice = true;
          setLastDone(tr("Cleanup complete — {0}", targetName(target)));
          setTarget("");
          return;
        }
      }

      if (result.status === "unconfirmed") setUnconfirmed({ target, detail: result.detail });
      else if (result.status === "sent") {
        if (combined) setFirmwareCompleted((old) => ({ ...old, [target]: "sent" }));
        else if (!plan?.supported || !resetting)
          setCompleted((old) => ({ ...old, [target]: "sent" }));
        setNotice({ target, confirmed: false });
      } else setError(tr("Unexpected transfer response. Check the keyboard before trying again."));
      if (plan?.supported) applyPlan(await api.getFlashPlan(build.id));
      if (sequential && result.status === "sent" && !needsReset) {
        finishedDevice = true;
        setLastDone(tr("Firmware sent — {0}", targetName(target)));
        setNotice(null);
        setTarget("");
      }
    } catch (e) {
      setError(String(e));
      if (plan?.supported) {
        try {
          applyPlan(await api.getFlashPlan(build.id));
        } catch {
          /* Preserve the original transfer error. */
        }
      }
    } finally {
      watcher?.cancel();
      activeWatcher.current = null;
      setSequenceStage("");
      unsubscribe();
      if (readyForFinal) setStep(2);
      else if (finishedDevice) {
        clearVolume();
        setStep(0);
      } else {
        clearVolume();
        setStep(3);
      }
      setBusy(false);
    }
  };
  const confirm = async () => {
    const id = unconfirmed?.target ?? notice?.target;
    if (!id || locked) return;
    const restartOnly = resetting || !!(plan?.supported && plan.required);
    setConfiguring(true);
    try {
      if (plan?.supported) {
        await api.acknowledgeFlash(plan.pending?.buildId ?? build.id, receipt);
        applyPlan(await api.getFlashPlan(build.id));
      } else setCompleted((old) => ({ ...old, [id]: "confirmed" }));
      setNotice({ target: id, confirmed: true, restartOnly, reset: !!plan?.pending?.reset });
      setUnconfirmed(null);
      if (sequential && !plan?.pending?.reset && !resetDevice?.retired) {
        clearVolume();
        setNotice(null);
        setReceipt("");
        setTarget("");
        setLastDone(tr("Firmware sent — {0}", targetName(id)));
        setStep(0);
      } else if (combined && plan?.pending?.reset && !resetDevice?.retired) {
        clearVolume();
        setNotice(null);
        setStep(1);
      }
    } catch (e) {
      setError(String(e));
    } finally {
      setConfiguring(false);
    }
  };
  const restart = (retry: boolean) => {
    clearVolume();
    setError("");
    setNotice(null);
    setUnconfirmed(null);
    setReceipt("");
    if (!retry) setTarget("");
    setStep(retry ? 1 : 0);
  };
  const titles = [
    hasDongle ? tr("Which device are you flashing?") : tr("Which half are you flashing?"),
    tr("Connect {0} by USB", targetName(target)),
    tr(
      combined
        ? needsReset
          ? "Review pairing cleanup"
          : "Review final firmware"
        : "Review and send",
    ),
    tr("Check the result"),
  ];
  const PanelIcon =
    step === 0
      ? Keyboard
      : step === 1
        ? Cable
        : step === 2
          ? ArrowDownToLine
          : unconfirmed
            ? TriangleAlert
            : error
              ? CircleX
              : CircleCheck;
  const selectedVolume = volumes.find((v) => v.path === volume);
  const resetNeedsAcknowledgement = !!(
    plan?.supported &&
    resetResult &&
    notice &&
    !notice.confirmed
  );
  const changePhase = async (reset: boolean) => {
    if (locked || reset === resetting) return;
    if (sequential && plan?.supported) {
      if (!reset && plan.skipWarning) {
        setSkipDevice("__all__");
        setSkipError("");
        return;
      }
      setConfiguring(true);
      try {
        applyPlan(await api.setFlashMode(build.id, reset));
        setResetting(reset);
        setSkippedThisRun([]);
        setLastDone("");
        restart(false);
      } catch (e) {
        setSetupError(String(e));
      } finally {
        setConfiguring(false);
      }
    } else {
      if (!reset && plan?.supported && !plan.canFlash) return;
      setResetting(reset);
      if (reset && !plan?.required) setResetCompleted({});
      restart(false);
    }
  };
  const startDevice = async () => {
    if (locked || !target) return;
    if (sequential && plan?.supported) {
      setConfiguring(true);
      try {
        applyPlan(
          await api.prepareFlashDevice(
            build.id,
            target,
            resetting && !skippedThisRun.includes(target),
          ),
        );
        setLastDone("");
        clearVolume();
        setStep(1);
      } catch (e) {
        setError(String(e));
      } finally {
        setConfiguring(false);
      }
    } else setStep(1);
  };
  const resetGuide = async () => {
    if (locked) return;
    setConfiguring(true);
    try {
      if (plan?.supported) {
        const next = await api.restartFlashGuide(build.id);
        applyPlan(next);
        setResetting(sequential ? next.mode === "cleanup" : next.required && !next.canFlash);
      } else {
        setFirmwareCompleted({});
        setResetCompleted({});
        setResetting(false);
      }
      setSkippedThisRun([]);
      setLastDone("");
      setSetupError("");
      restart(false);
    } catch (e) {
      setSetupError(String(e));
    } finally {
      setConfiguring(false);
    }
  };
  const declareSetup = async (variantID: string) => {
    setConfiguring(true);
    setSetupError("");
    try {
      const next = await api.setInstalledTopology(build.id, variantID);
      applyPlan(next);
      setResetting(
        sequential
          ? next.mode === "cleanup" || (!next.mode && !!next.migration)
          : next.required && !next.canFlash,
      );
    } catch (e) {
      setSetupError(String(e));
    } finally {
      setConfiguring(false);
    }
  };
  const chooseResetController = async (controller: string) => {
    setConfiguring(true);
    setError("");
    clearVolume();
    try {
      applyPlan(await api.setResetController(build.id, target, controller));
    } catch (e) {
      setError(String(e));
    } finally {
      setConfiguring(false);
    }
  };
  const reportExternal = async () => {
    setConfiguring(true);
    setSetupError("");
    try {
      applyPlan(await api.reportExternalFlash(build.id));
      setResetting(true);
      restart(false);
    } catch (e) {
      setSetupError(String(e));
    } finally {
      setConfiguring(false);
    }
  };

  const undoSetup = async () => {
    if (locked) return;
    setConfiguring(true);
    setSetupError("");
    try {
      const next = await api.undoFlashSetupSelection(build.id);
      applyPlan(next);
      setResetting(
        sequential
          ? next.mode === "cleanup" || (!next.mode && !!next.migration)
          : next.required && !next.canFlash,
      );
      restart(false);
    } catch (e) {
      setSetupError(String(e));
    } finally {
      setConfiguring(false);
    }
  };

  return (
    <div className="modal-backdrop">
      <section
        className={`modal-card flash-modal ${plan?.supported ? "with-topology" : ""} ${plan?.needsSetup ? "choosing-setup" : ""}`}
        inert={!!skipDevice}
        role="dialog"
        aria-modal="true"
        aria-labelledby="flash-title"
        aria-busy={locked}
      >
        <div className="section-toolbar">
          <div>
            <h2 id="flash-title">
              {combined
                ? tr("Clear pairing and install firmware")
                : resetting
                  ? tr("Reset keyboard pairing")
                  : tr("Flash firmware to keyboard")}
            </h2>
          </div>
          <div className="flash-header-actions">
            <button
              className="btn"
              aria-label={tr("Restart guide")}
              title={tr("Clear guide progress only; controller settings are kept.")}
              disabled={locked}
              onClick={resetGuide}
            >
              <RotateCcw size={19} aria-hidden="true" />
            </button>
            <button className="btn" disabled={busy || selecting || configuring} onClick={onClose}>
              {tr("Close")}
            </button>
          </div>
        </div>

        {!plan && (
          <div className="notice flash-transfer-status" role={planError ? "alert" : "status"}>
            {planError ? localizeMessage(planError) : tr("Checking the required flashing steps…")}
          </div>
        )}
        {plan?.supported && (!sequential || plan.needsSetup) && (
          <FlashTopology
            plan={plan}
            busy={locked}
            resetting={resetting}
            sequential={sequential}
            onDeclare={declareSetup}
            onExternal={reportExternal}
            onPhase={(value) => void changePhase(value)}
            onUndoSetup={undoSetup}
          />
        )}
        {sequential && plan?.migration && resetting && step === 0 && (
          <p className="notice flash-migration-warning" role="note">
            {tr("Architecture changed. Pairing cleanup is recommended.")}{" "}
            <button className="btn" disabled={locked} onClick={() => void changePhase(false)}>
              {tr("Skip cleanup")}
            </button>
          </p>
        )}
        {sequential && resetting && plan?.needsRebuild && (
          <p className="notice error" role="alert">
            {tr("Rebuild this firmware to enable pairing cleanup.")}
          </p>
        )}
        {setupError && (
          <p className="notice error" role="alert">
            {localizeMessage(setupError)}
          </p>
        )}

        {plan && !plan.needsSetup && (!plan.needsRebuild || sequential) && (
          <>
            {!sequential && variant.features?.includes("sequential-reset-flash") && (
              <p className="notice" role="note">
                <strong>{tr("Rebuild to use cleanup and installation together")}</strong>{" "}
                {tr(
                  "This firmware was compiled before automatic bootloader return was available. Close this guide and choose Save and build. Updating the app alone does not update previously compiled firmware.",
                )}
              </p>
            )}
            {step === 0 &&
              (resetTargets.length > 0 || sequential) &&
              (!plan.required || sequential) && (
                <section className="flash-mode" aria-labelledby="flash-operation-title">
                  <h3 id="flash-operation-title" className="sr-only">
                    {tr("What would you like to do?")}
                  </h3>
                  <div
                    className="flash-operation-options"
                    role="group"
                    aria-labelledby="flash-operation-title"
                  >
                    <button
                      className="btn flash-operation"
                      aria-label={tr("Update firmware")}
                      aria-pressed={!resetting}
                      disabled={locked}
                      onClick={() => changePhase(false)}
                    >
                      <span className="flash-operation-title">
                        <ArrowDownToLine size={20} aria-hidden="true" />
                        {tr("Update firmware")}
                        {!resetting && (
                          <Check className="flash-operation-check" size={18} aria-hidden="true" />
                        )}
                      </span>
                    </button>
                    <button
                      className="btn flash-operation"
                      aria-label={tr(
                        sequential ? "Clear pairing and install firmware" : "Clear pairing",
                      )}
                      aria-pressed={resetting}
                      disabled={locked}
                      onClick={() => changePhase(true)}
                    >
                      <span className="flash-operation-title">
                        <RotateCcw size={20} aria-hidden="true" />
                        {tr(sequential ? "Clear pairing and install firmware" : "Clear pairing")}
                        {resetting && (
                          <Check className="flash-operation-check" size={18} aria-hidden="true" />
                        )}
                      </span>
                    </button>
                  </div>
                </section>
              )}
            {resetting && !sequential && !plan.required && (
              <p className="notice" role="note">
                {tr(
                  "Reset firmware clears Bluetooth bonds and stored ZMK settings, including Studio changes. Send it to each device, let it restart, then re-enter the bootloader and install its keyboard firmware. It does not erase the bootloader or your project in this app.",
                )}
              </p>
            )}

            <ol
              className={`flash-progress ${combined ? "five-stages" : ""}`}
              aria-label={tr("Flashing steps")}
            >
              {(combined
                ? ["Device", "Connect", "Clean", "Install", "Result"]
                : ["Device", "Connect", "Install", "Result"]
              ).map((label, index) => {
                const active = combined
                  ? step === 0
                    ? lastDone && !target
                      ? 4
                      : 0
                    : step === 1
                      ? 1
                      : step === 2
                        ? needsReset && sequenceStage !== "Waiting for automatic bootloader return…"
                          ? 2
                          : 3
                        : 4
                  : step === 0 && lastDone && !target
                    ? 3
                    : step;
                return (
                  <li
                    key={label}
                    className={`${index === active ? "current" : ""} ${index === 2 && sendIssue ? sendIssue : index < active ? "complete" : ""}`}
                    aria-current={index === active ? "step" : undefined}
                  >
                    <span className="flash-progress-number" aria-hidden="true">
                      {index === 2 && sendIssue ? (
                        unconfirmed ? (
                          <TriangleAlert size={18} />
                        ) : (
                          <CircleX size={18} />
                        )
                      ) : index < active ? (
                        <Check size={18} />
                      ) : (
                        index + 1
                      )}
                    </span>
                    <span>{tr(label)}</span>
                  </li>
                );
              })}
            </ol>

            <section
              className={`flash-wizard-panel ${step === 3 ? resultKind : ""}`}
              aria-labelledby="flash-step-title"
            >
              <div className="flash-panel-heading">
                <PanelIcon className="flash-panel-icon" size={48} aria-hidden="true" />
                <div>
                  <h3 id="flash-step-title" tabIndex={-1} ref={heading}>
                    {titles[step]}
                  </h3>
                </div>
              </div>

              {step === 0 && (
                <>
                  {lastDone && (
                    <p className="flash-done-message" role="status">
                      <Check size={16} aria-hidden="true" />
                      {lastDone}
                    </p>
                  )}
                  <div
                    className="flash-targets"
                    role="group"
                    aria-label={tr(hasDongle ? "Connected device" : "Connected half")}
                  >
                    {targets.map((t) => (
                      <div
                        key={t.id}
                        className={`flash-device-card ${combined ? "with-history" : ""} ${target === t.id ? "selected" : ""}`}
                      >
                        <button
                          className="btn flash-target"
                          aria-label={tr(t.name)}
                          aria-pressed={target === t.id}
                          disabled={locked}
                          onClick={() => {
                            setTarget(t.id);
                            setLastDone("");
                            clearVolume();
                          }}
                        >
                          {t.kind === "dongle" ? (
                            <Usb size={28} aria-hidden="true" />
                          ) : (
                            <Keyboard size={28} aria-hidden="true" />
                          )}
                          <span>{tr(t.name)}</span>
                          <small>
                            {completed[t.id] ? (
                              <>
                                <Check size={16} aria-hidden="true" />
                                {tr("Completed")}
                              </>
                            ) : (
                              tr("Pending")
                            )}
                          </small>
                        </button>
                        {combined && target === t.id && (
                          <details className="flash-card-details">
                            <summary>{tr("Details")}</summary>
                            <DeviceFlashStatus
                              plan={plan}
                              deviceId={t.id}
                              name={t.name}
                              retired={"retired" in t && t.retired}
                            />
                          </details>
                        )}
                        {resetting &&
                          (!sequential || target === t.id) &&
                          plan.required &&
                          (("retired" in t && t.retired) || sequential) && (
                            <button
                              className="btn flash-device-skip"
                              disabled={locked}
                              onClick={() => {
                                setSkipError("");
                                setSkipDevice(t.id);
                              }}
                            >
                              {tr("Skip cleanup for this device")}
                            </button>
                          )}
                      </div>
                    ))}
                  </div>
                  <details className="flash-help">
                    <summary>{tr("Help and details")}</summary>
                    <FlashGuidance key={JSON.stringify(completed)} buildId={build.id} />
                    <p className="hint">
                      {tr("Revision")} {build.revision.slice(0, 8)} ·{" "}
                      <BuildEnvironment build={build} />
                    </p>
                    <button className="btn" disabled={locked} onClick={reportExternal}>
                      {tr("I flashed outside the app or changed controllers")}
                    </button>
                  </details>
                </>
              )}

              {step === 1 && (
                <>
                  {resetting &&
                    resetDevice?.retired &&
                    (resetTargets.length > 1 ||
                      (!resetDevice.controller && resetTargets.some((t) => t.controller))) && (
                      <label className="form-label mb-3">
                        {tr("Controller in the retired device")}
                        <select
                          className="field"
                          aria-label={tr("Controller in the retired device")}
                          value={resetDevice.controller ?? ""}
                          disabled={locked}
                          onChange={(e) => void chooseResetController(e.target.value)}
                        >
                          <option value="" disabled>
                            {tr("Select the actual controller")}
                          </option>
                          {resetTargets.map((t) => (
                            <option key={t.id} value={t.controller}>
                              {tr(t.name)} · {t.board}
                            </option>
                          ))}
                        </select>
                      </label>
                    )}
                  {needsReset && !resetTarget && (
                    <p className="notice" role="alert">
                      {tr(
                        "Identify the controller before resetting. A matching UF2 family alone does not make reset firmware compatible.",
                      )}
                    </p>
                  )}

                  <p>
                    {tr(
                      "Enter bootloader using RESET or your key combo, then connect this device by USB.",
                    )}
                  </p>
                  <details className="flash-controller-details">
                    <summary>{tr("Controller instructions")}</summary>
                    <p>{tr(variant.instructions)}</p>
                  </details>
                  <div className="flash-volume-state" aria-live="polite">
                    {volume ? (
                      <HardDrive size={24} aria-hidden="true" />
                    ) : (
                      <LoaderCircle className="flash-spinner" size={24} aria-hidden="true" />
                    )}
                    <span>
                      {volume ? tr("Bootloader detected") : tr("Waiting for bootloader…")}
                    </span>
                  </div>
                  <label className="form-label" htmlFor="flash-volume">
                    {tr("Bootloader volume")}
                  </label>
                  <div className="flash-drive-controls">
                    <select
                      id="flash-volume"
                      className="field"
                      disabled={locked}
                      value={volume}
                      onChange={(e) => setVolume(e.target.value)}
                    >
                      <option value="">
                        {volumes.length ? tr("Select a volume") : tr("Waiting for bootloader…")}
                      </option>
                      {volumes.map((v) => (
                        <option key={v.path} value={v.path}>
                          {v.name} — {v.path} — {v.board}
                        </option>
                      ))}
                    </select>
                    <button className="btn" disabled={locked} onClick={manual}>
                      <FolderOpen size={18} aria-hidden="true" />
                      {tr("Select volume manually")}
                    </button>
                  </div>
                  {volume && <p className="flash-volume-path">{volume}</p>}
                  {(error || scanError) && (
                    <p className="notice error" role="alert">
                      {localizeMessage(error || scanError)}
                    </p>
                  )}
                </>
              )}

              {step === 2 && (
                <>
                  {combined && !needsReset && plan?.bootloaderReturned?.[target] && !busy && (
                    <div className="notice flash-transfer-status" role="status">
                      <strong>
                        {tr("Automatic bootloader return detected — {0}", targetName(target))}
                      </strong>
                    </div>
                  )}
                  {combined &&
                    !needsReset &&
                    plan?.resetDone[target] === "confirmed" &&
                    !plan?.bootloaderReturned?.[target] && (
                      <p className="notice" role="note">
                        {tr(
                          "The reset restart was acknowledged manually. Automatic bootloader return was not recorded.",
                        )}
                      </p>
                    )}

                  {needsReset && plan.supported && plan.required && !busy && (
                    <p className="notice flash-transfer-status" role="note">
                      {tr("This clears Bluetooth pairings and stored Studio settings.")}
                    </p>
                  )}
                  {busy && transfer && (
                    <div className="notice flash-transfer-status" aria-live="polite">
                      <strong>{tr(sequenceStage || phaseLabels[transfer.stage])}</strong>
                      {transfer.total > 0 && (
                        <p>
                          {tr(
                            "{0} / {1} bytes accepted by the operating system",
                            transfer.written,
                            transfer.total,
                          )}
                        </p>
                      )}
                      <p>
                        {tr(
                          "Copied bytes do not confirm that the controller has finished flashing.",
                        )}
                      </p>
                    </div>
                  )}
                  {stalled && (
                    <div className="notice flash-transfer-status stalled" role="alert">
                      <strong>{tr("The USB transfer is taking longer than expected.")}</strong>
                      <p>
                        {tr(
                          "The operating system has not completed this step. If the device stays stuck, disconnect the selected controller, reconnect it in bootloader mode and wait for the pending transfer to return before retrying. Do not start another copy at the same time.",
                        )}
                      </p>
                      <p>
                        {tr("The app will not retry automatically or mark this device as flashed.")}
                      </p>
                    </div>
                  )}
                  {needsReset && (
                    <strong className="flash-reset-artifact">
                      {tr("Reset pairing")} — {resetTarget?.artifact}
                    </strong>
                  )}
                  <dl className="flash-review">
                    <div>
                      <dt>
                        <Keyboard size={20} aria-hidden="true" />
                        {tr(hasDongle ? "Connected device" : "Connected half")}
                      </dt>
                      <dd>{targetName(target)}</dd>
                    </div>
                    <div>
                      <dt>
                        <HardDrive size={20} aria-hidden="true" />
                        {tr("Bootloader volume")}
                      </dt>
                      <dd>
                        {selectedVolume?.name}
                        <span className="flash-volume-path">{volume}</span>
                      </dd>
                    </div>
                    <div>
                      <dt>
                        <ArrowDownToLine size={20} aria-hidden="true" />
                        {tr("Firmware")}
                      </dt>
                      <dd>
                        {
                          build.artifacts.find(
                            (a) =>
                              a.targetId === (needsReset && resetTarget ? resetTarget.id : target),
                          )?.name
                        }
                      </dd>
                    </div>
                  </dl>
                  {scanError && (
                    <p className="notice error" role="alert">
                      {localizeMessage(scanError)}
                    </p>
                  )}
                </>
              )}

              {step === 3 && unconfirmed && (
                <div className="flash-warning" role="alert">
                  <div>
                    <strong>
                      {tr(
                        combined && !resetResult
                          ? "Final firmware transfer not confirmed — {0}"
                          : "Transfer not confirmed — {0}",
                        targetName(unconfirmed.target),
                      )}
                    </strong>
                    <p>
                      {tr(
                        "The file copy finished, but the system could not confirm the final write. The controller may have restarted, or an I/O error may have occurred.",
                      )}
                    </p>
                    <p>
                      {resetResult
                        ? tr(
                            "Wait for the controller to restart. Confirming a restart does not verify that settings were cleared. Re-enter the bootloader and install the keyboard firmware before testing keys.",
                          )
                        : plan?.supported && plan.required
                          ? tr(
                              "During migration, acknowledge this controller's restart to continue with the other devices. Test keyboard operation after all matching firmwares are installed.",
                            )
                          : tr(
                              "Wait for the keyboard to restart and test the new layout. Confirm only if it works. Otherwise, reconnect in bootloader mode and retry.",
                            )}
                    </p>
                    <details>
                      <summary>{tr("Technical details")}</summary>
                      <pre>{unconfirmed.detail}</pre>
                    </details>
                  </div>
                </div>
              )}
              {step === 3 && error && !notice && !unconfirmed && (
                <div className="flash-failure" role="alert">
                  <strong>{tr("Transfer failed — {0}", targetName(target))}</strong>
                  <p>{localizeMessage(error)}</p>
                  <p>{tr("Reconnect the selected half in bootloader mode to try again.")}</p>
                </div>
              )}
              {step === 3 && notice && (
                <div className="flash-success" role="status">
                  <div>
                    <strong>
                      {resetResult
                        ? tr(
                            resetNeedsAcknowledgement
                              ? "Reset file sent — {0}"
                              : "Reset transfer acknowledged — {0}",
                            targetName(notice.target),
                          )
                        : notice.restartOnly
                          ? tr(
                              combined
                                ? "Final firmware transfer acknowledged — {0}"
                                : "Firmware restart acknowledged — {0}",
                              targetName(notice.target),
                            )
                          : notice.confirmed
                            ? tr(
                                "Keyboard operation confirmed by you — {0}",
                                targetName(notice.target),
                              )
                            : tr(
                                combined ? "Final firmware sent — {0}" : "File sent — {0}",
                                targetName(notice.target),
                              )}
                    </strong>
                    <p>
                      {resetResult
                        ? resetNeedsAcknowledgement
                          ? tr(
                              "Wait for this controller to restart, then acknowledge it below. This does not verify that stored settings were erased.",
                            )
                          : tr(
                              combined
                                ? "Cleanup is acknowledged. Disconnect this retired controller; it does not receive final keyboard firmware."
                                : "Let the controller restart, then reset the next device. After resetting all devices, install their keyboard firmware before testing keys.",
                            )
                        : notice.restartOnly
                          ? tr(
                              "Finish installing the matching firmware on all devices, then test the keyboard. A restart acknowledgement does not confirm keyboard operation.",
                            )
                          : notice.confirmed
                            ? tr(
                                "You can now connect the next half in bootloader mode, or close this window.",
                              )
                            : tr(
                                combined
                                  ? "The final firmware was sent. After observing this controller restart, finish the device below to return to device selection. Test the keyboard after every device is installed."
                                  : "Wait for the keyboard to restart and test the new layout. Then connect the next half in bootloader mode if needed.",
                              )}
                    </p>
                  </div>
                </div>
              )}
            </section>
            {step === 3 && combined && plan && (
              <details className="flash-result-history">
                <summary>{tr("Details")}</summary>
                <DeviceFlashStatus
                  plan={plan}
                  deviceId={target}
                  name={targetName(target)}
                  retired={!!resetDevice?.retired}
                />
                <p className="hint">
                  {tr(
                    "These are recorded transfers and restart observations. They do not independently verify erased settings or keyboard operation.",
                  )}
                </p>
              </details>
            )}
            {step === 3 && error && (notice || unconfirmed) && (
              <p className="notice error" role="alert">
                {localizeMessage(error)}
              </p>
            )}

            {!sequential && !combined && Object.keys(completed).length > 0 && (
              <div className="flash-completed" aria-label={tr("Transfer progress")}>
                {targets.map((t) => (
                  <span key={t.id} className={completed[t.id] ? "complete" : ""}>
                    {completed[t.id] === "skipped" ? (
                      <Info size={16} aria-hidden="true" />
                    ) : completed[t.id] ? (
                      <CircleCheck size={16} aria-hidden="true" />
                    ) : (
                      <Keyboard size={16} aria-hidden="true" />
                    )}
                    {tr(t.name)}
                    {completed[t.id] && (
                      <small>
                        {completed[t.id] === "skipped"
                          ? tr("Cleanup skipped")
                          : completed[t.id] === "confirmed"
                            ? tr("Confirmed by you")
                            : tr("File sent")}
                      </small>
                    )}
                  </span>
                ))}
              </div>
            )}

            <div className="flash-wizard-footer">
              {step < 3 && (
                <>
                  <button
                    className="btn"
                    disabled={step === 0 || locked}
                    onClick={() => {
                      setError("");
                      setStep(step === 2 ? 1 : 0);
                    }}
                  >
                    <ArrowLeft size={20} aria-hidden="true" />
                    {tr("Previous step")}
                  </button>
                  {step < 2 ? (
                    <button
                      className="btn primary"
                      disabled={
                        locked || (step === 0 ? !target : !volume || (needsReset && !resetTarget))
                      }
                      onClick={() => (step === 0 ? void startDevice() : setStep(2))}
                    >
                      {tr("Next step")}
                      <ArrowRight size={20} aria-hidden="true" />
                    </button>
                  ) : (
                    <button
                      className="btn primary flash-send-button"
                      disabled={locked || !target || !volume || (needsReset && !resetTarget)}
                      onClick={send}
                    >
                      {busy ? (
                        <LoaderCircle className="flash-spinner" size={22} aria-hidden="true" />
                      ) : (
                        <ArrowDownToLine size={22} aria-hidden="true" />
                      )}
                      {busy
                        ? tr(
                            combined
                              ? needsReset
                                ? "Sending reset firmware…"
                                : "Sending final firmware…"
                              : "Sending firmware…",
                          )
                        : tr(
                            combined
                              ? needsReset
                                ? "Flash reset{0}"
                                : "Flash final firmware{0}"
                              : "Send firmware{0}",
                            ` — ${targetName(target)}`,
                          )}
                    </button>
                  )}
                </>
              )}
              {step === 3 && unconfirmed && (
                <>
                  <button className="btn" disabled={locked} onClick={() => restart(true)}>
                    <RotateCcw size={20} aria-hidden="true" />
                    {tr("Reconnect and retry")}
                  </button>
                  <button className="btn primary" disabled={locked} onClick={confirm}>
                    <CircleCheck size={20} aria-hidden="true" />
                    {tr(
                      resetting || (plan?.supported && plan.required)
                        ? "Controller restarted — acknowledge"
                        : "Keyboard works — confirm",
                    )}
                  </button>
                </>
              )}
              {step === 3 && error && !notice && !unconfirmed && (
                <>
                  <button className="btn" onClick={() => restart(false)}>
                    {tr("Choose another half")}
                  </button>
                  <button className="btn primary" onClick={() => restart(true)}>
                    <RotateCcw size={20} aria-hidden="true" />
                    {tr("Reconnect and retry")}
                  </button>
                </>
              )}
              {step === 3 &&
                notice &&
                !resetNeedsAcknowledgement &&
                !(combined && !resetResult) && (
                  <>
                    <button className="btn" onClick={allSent ? () => restart(false) : onClose}>
                      {allSent ? tr("Flash again") : tr("Close")}
                    </button>
                    <button
                      className="btn primary"
                      onClick={
                        allSent
                          ? resetting && !sequential
                            ? () => {
                                setResetting(false);
                                restart(false);
                              }
                            : onClose
                          : () => restart(false)
                      }
                    >
                      {allSent ? (
                        <Check size={20} aria-hidden="true" />
                      ) : (
                        <ArrowRight size={20} aria-hidden="true" />
                      )}
                      {allSent
                        ? tr(
                            resetting && !sequential ? "Continue with keyboard firmware" : "Finish",
                          )
                        : tr(hasDongle ? "Flash next device" : "Flash next half")}
                    </button>
                  </>
                )}
              {step === 3 && notice && combined && !resetResult && (
                <>
                  <button className="btn" onClick={onClose}>
                    {tr("Close and resume later")}
                  </button>
                  <button className="btn primary" disabled={locked} onClick={confirm}>
                    <Check size={20} aria-hidden="true" />
                    {tr("Controller restarted — finish device")}
                  </button>
                </>
              )}
              {step === 3 && resetNeedsAcknowledgement && (
                <>
                  <button className="btn" disabled={locked} onClick={() => restart(true)}>
                    {tr("Reconnect and retry")}
                  </button>
                  <button className="btn primary" disabled={locked} onClick={confirm}>
                    <Check size={20} />
                    {tr("Controller restarted — acknowledge")}
                  </button>
                </>
              )}
            </div>
          </>
        )}
      </section>
      {skipDevice && (
        <SkipCleanupDialog
          all={skipDevice === "__all__"}
          device={skipDevice === "__all__" ? tr("All devices") : targetName(skipDevice)}
          active={sequential && !plan?.resetDevices.find((d) => d.id === skipDevice)?.retired}
          busy={configuring}
          error={skipError}
          onCancel={() => setSkipDevice("")}
          onAcknowledge={async () => {
            setConfiguring(true);
            setSkipError("");
            try {
              if (skipDevice === "__all__") {
                applyPlan(await api.setFlashMode(build.id, false, true));
                setResetting(false);
                restart(false);
              } else {
                applyPlan(await api.skipRetiredReset(build.id, skipDevice));
                setSkippedThisRun((old) => [...old, skipDevice]);
              }
              setSkipDevice("");
            } catch (e) {
              setSkipError(String(e));
            } finally {
              setConfiguring(false);
            }
          }}
        />
      )}
    </div>
  );
}
