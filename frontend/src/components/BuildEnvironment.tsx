import type { Build } from "../types/keyboard";
import { tr } from "../i18n";

export function buildMethod(build: Build) {
  return build.environment?.provider.startsWith("native")
    ? tr("Integrated (experimental)")
    : "Docker";
}

export function BuildEnvironment({ build }: { build: Build }) {
  const env = build.environment;
  return (
    <span
      className="badge"
      title={
        env
          ? [
              `ZMK: ${env.zmkRevision}`,
              env.image,
              env.catalogId && `${tr("Environment")}: ${env.catalogId}`,
              env.toolchainId && `${tr("Toolchain")}: ${env.toolchainId}`,
            ]
              .filter(Boolean)
              .join("\n")
          : tr("Legacy build: compiler details were not recorded.")
      }
    >
      {buildMethod(build)}
      {env?.catalogId && ` · ${env.catalogId.slice(0, 8)}`}
    </span>
  );
}
