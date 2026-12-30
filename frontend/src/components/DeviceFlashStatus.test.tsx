import { render, screen } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";
import { DeviceFlashStatus } from "./DeviceFlashStatus";
import { useAppPreferences } from "../i18n";
import type { FlashPlan } from "../types/keyboard";
const plan = (): FlashPlan => ({
  supported: true,
  needsSetup: false,
  required: true,
  canFlash: false,
  needsRebuild: false,
  from: "",
  to: "",
  options: [],
  resetDevices: [],
  resetDone: { dongle: "confirmed" },
  firmwareDone: {},
  bootloaderReturned: { dongle: true },
});
beforeEach(() => useAppPreferences.setState({ locale: "en" }));
it("distinguishes completed reset and USB return from pending final firmware", () => {
  render(<DeviceFlashStatus plan={plan()} deviceId="dongle" name="USB dongle" />);
  expect(screen.getByText("Reset transfer recorded")).toBeVisible();
  expect(screen.getByText("Detected automatically")).toBeVisible();
  expect(screen.getByText("No completed transfer")).toBeVisible();
});
it("records final firmware separately without upgrading manual restart to automatic detection", () => {
  const p = plan();
  p.firmwareDone.dongle = "confirmed";
  p.bootloaderReturned = {};
  render(<DeviceFlashStatus plan={p} deviceId="dongle" name="USB dongle" />);
  expect(screen.getByText("Transfer acknowledged by you")).toBeVisible();
  expect(screen.getByText("Not recorded")).toBeVisible();
  expect(screen.queryByText("Detected automatically")).not.toBeInTheDocument();
});
it("identifies an uncertain final transfer in Portuguese", () => {
  useAppPreferences.setState({ locale: "pt-BR" });
  const p = plan();
  p.pending = {
    buildId: "b",
    deviceId: "dongle",
    receiptId: "r",
    reset: false,
    status: "unconfirmed",
    detail: "USB",
  };
  render(<DeviceFlashStatus plan={p} deviceId="dongle" name="USB dongle" />);
  expect(screen.getByText("Firmware final")).toBeVisible();
  expect(screen.getByText("Escrita final sem confirmação")).toBeVisible();
});
