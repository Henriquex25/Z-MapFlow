import { afterEach, expect, it, vi } from "vitest";
import { watchBootloaderReturn } from "./bootloaderReturn";
const drive = { path: "/UF2", name: "UF2", board: "nRF52840" };
afterEach(() => vi.useRealTimers());
it("requires removal and the same unambiguous volume to return", async () => {
  vi.useFakeTimers();
  const scan = vi
    .fn()
    .mockResolvedValueOnce([drive])
    .mockResolvedValueOnce([])
    .mockResolvedValue([drive]);
  const watcher = watchBootloaderReturn(drive, scan, 1500);
  await vi.advanceTimersByTimeAsync(500);
  expect(await watcher.returned).toEqual(drive);
});
it.each(["unchanged", "different path", "different board", "ambiguous", "scan error"])(
  "does not auto-continue on %s",
  async (kind) => {
    vi.useFakeTimers();
    const scan = vi.fn().mockResolvedValue([]);
    if (kind === "unchanged") scan.mockResolvedValue([drive]);
    if (kind === "different path") scan.mockResolvedValue([{ ...drive, path: "/other" }]);
    if (kind === "different board")
      scan.mockResolvedValueOnce([]).mockResolvedValue([{ ...drive, board: "other" }]);
    if (kind === "ambiguous")
      scan.mockResolvedValueOnce([]).mockResolvedValue([drive, { ...drive, path: "/other" }]);
    if (kind === "scan error") scan.mockRejectedValue(Error("scan failed"));
    const watcher = watchBootloaderReturn(drive, scan, 1000);
    await vi.advanceTimersByTimeAsync(1000);
    expect(await watcher.returned).toBeNull();
  },
);
it("cancels before a return can authorize another transfer", async () => {
  vi.useFakeTimers();
  const watcher = watchBootloaderReturn(drive, vi.fn().mockResolvedValue([]));
  watcher.cancel();
  await vi.advanceTimersByTimeAsync(250);
  expect(await watcher.returned).toBeNull();
});
