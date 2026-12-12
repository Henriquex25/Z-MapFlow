import { useEffect, useState } from "react";
import { api } from "../services/api";
import { localizeMessage, tr, useLocale } from "../i18n";
import type { CompilationState, Project } from "../types/keyboard";
import { HelpTip } from "./HelpTip";

export function DockerRecoveryHint({
  project,
  error,
  onOpenSettings,
}: {
  project?: Project;
  error: string;
  onOpenSettings?: () => void;
}) {
  useLocale();
  const [advice, setAdvice] = useState<CompilationState | null>(null);
  useEffect(() => {
    let alive = true;
    setAdvice(null);
    if (!project) return;
    const timer = setTimeout(() => {
      api
        .compilationStatus(project)
        .then((value) => {
          if (alive) setAdvice(value);
        })
        .catch(() => {});
    }, 200);
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [project]);
  const compatible = !!advice?.package && !advice.unsupported;
  return (
    <div className="docker-recovery">
      <div className="notice" role="status">
        <p>
          {tr(
            compatible
              ? "Docker is not available. Start Docker or try Integrated (experimental)."
              : "Docker is not available. Start Docker and try again.",
          )}
          {advice?.unsupported && (
            <>
              {" "}
              <HelpTip text={localizeMessage(advice.unsupported)} />
            </>
          )}
        </p>
        {compatible && onOpenSettings && (
          <button className="btn" onClick={onOpenSettings}>
            {tr("Compiler settings")}
          </button>
        )}
      </div>
      <details>
        <summary>{tr("Technical details")}</summary>
        <p className="hint">{localizeMessage(error)}</p>
      </details>
    </div>
  );
}
