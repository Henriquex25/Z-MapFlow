import { tr } from "../i18n";
import type { FlashPlan } from "../types/keyboard";

// Recorded transfers and observed USB transitions are not firmware readback.
export function DeviceFlashStatus({
  plan,
  deviceId,
  name,
  retired = false,
}: {
  plan: FlashPlan;
  deviceId: string;
  name: string;
  retired?: boolean;
}) {
  const reset = plan.resetDone[deviceId];
  const firmware = plan.firmwareDone[deviceId];
  const returned = !!plan.bootloaderReturned?.[deviceId];
  const pending = plan.pending?.deviceId === deviceId ? plan.pending : undefined;
  const rows = [
    [
      "Pairing cleanup",
      reset === "skipped"
        ? "Skipped by you"
        : reset
          ? returned
            ? "Reset transfer recorded"
            : "Restart acknowledged by you"
          : pending?.reset
            ? "Awaiting restart acknowledgement"
            : "Pending",
      !!reset,
    ],
    [
      "Bootloader return",
      returned
        ? "Detected automatically"
        : reset === "skipped"
          ? "Not needed"
          : reset
            ? "Not recorded"
            : "Pending",
      returned,
    ],
    [
      "Final firmware",
      retired
        ? "Not applicable"
        : firmware === "confirmed"
          ? "Transfer acknowledged by you"
          : firmware
            ? "File sent"
            : pending && !pending.reset
              ? pending.status === "sent"
                ? "Sent — awaiting your confirmation"
                : "Final write unconfirmed"
              : "No completed transfer",
      !!firmware,
    ],
  ] as const;
  return (
    <dl className="flash-device-status" aria-label={tr("Operation history — {0}", tr(name))}>
      {rows.map(([label, value, done]) => (
        <div key={label} className={done ? "recorded" : "pending"}>
          <dt>{tr(label)}</dt>
          <dd>{tr(value)}</dd>
        </div>
      ))}
    </dl>
  );
}
