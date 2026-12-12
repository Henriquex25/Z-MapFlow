import { tr } from "../i18n";

export const formatBytes = (n: number) =>
  n >= 1 << 30 ? `${(n / (1 << 30)).toFixed(1)} GiB` : `${(n / (1 << 20)).toFixed(0)} MiB`;
export const preparationLabel = (stage: string) =>
  tr(
    (
      {
        download: "Downloading compiler packages",
        extract: "Installing compiler packages",
        verify: "Verifying compiler files",
        workspace: "Preparing compiler workspace",
        cleanup: "Cleaning compiler storage",
      } as Record<string, string>
    )[stage] ?? "Preparing integrated environment",
  );
