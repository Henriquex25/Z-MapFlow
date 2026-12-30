import type { Volume } from "../types/keyboard";

// Observe removal AND return; an unchanged mounted drive is never a reboot.
// Only the selected path and board may continue automatically. Changed paths,
// ambiguous drives and scan errors fall back to the guide's manual recovery.
export function watchBootloaderReturn(
  selected: Volume,
  scan: () => Promise<Volume[]>,
  timeoutMs = 45000,
) {
  let stopped = false;
  let removed = false;
  const returned = (async () => {
    const deadline = Date.now() + timeoutMs;
    while (!stopped && Date.now() < deadline) {
      try {
        const volumes = await scan();
        if (stopped) return null;
        if (!volumes.some((v) => v.path === selected.path)) removed = true;
        const match = volumes.find((v) => v.path === selected.path && v.board === selected.board);
        if (removed && volumes.length === 1 && match) return match;
      } catch {
        // A failed scan does not establish USB removal.
      }
      await new Promise((resolve) => setTimeout(resolve, 250));
    }
    return null;
  })();
  return {
    returned,
    cancel: () => {
      stopped = true;
    },
  };
}
