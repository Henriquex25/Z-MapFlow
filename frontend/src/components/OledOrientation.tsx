import { tr, useLocale } from "../i18n";
import { useKeyboardStore } from "../store/useKeyboardStore";
import {
  oledRotationTargets,
  OLED_ROTATION_SNIPPET,
  OLED_PORTRAIT_SNIPPET,
  OLED_NUMBER_SNIPPET,
  OLED_NAME_NUMBER_SNIPPET,
  OLED_PORTRAIT_SNIPPETS,
} from "../utils/oledRotation";
import { HelpTip } from "./HelpTip";
import type { Plugin } from "../types/keyboard";

export function OledOrientation({ variant }: { variant: Plugin["variants"][number] }) {
  useLocale();
  const project = useKeyboardStore((s) => s.project);
  const edit = useKeyboardStore((s) => s.edit);
  const targets = oledRotationTargets(variant);
  const portraitSupported = variant.features?.includes("oled-portrait");
  function update(targetId: string, remove: string[], add: string[]) {
    edit((p) => {
      p.buildTargets ??= [];
      let settings = p.buildTargets.find((t) => t.targetId === targetId);
      if (!settings) {
        settings = { targetId };
        p.buildTargets.push(settings);
      }
      settings.snippets = [...(settings.snippets ?? []).filter((s) => !remove.includes(s)), ...add];
    });
  }
  if (!project || !targets.length) return null;
  return (
    <div className="mt-3">
      <h4>{tr("OLED orientation")}</h4>
      <div className="flex flex-wrap gap-4 mt-2">
        {targets.map((target) => {
          const snippets =
            project.buildTargets?.find((t) => t.targetId === target.id)?.snippets ?? [];
          const portrait = snippets.includes(OLED_PORTRAIT_SNIPPET);
          const layerAvailable =
            target.role !== "peripheral" || project.options.peripheralStatusSync;
          return (
            <div key={target.id} className="oled-target-settings">
              {portraitSupported && (
                <label>
                  {tr("{0} OLED layout", tr(target.name))}
                  <select
                    className="field"
                    disabled={!project.options.display}
                    value={portrait ? "portrait" : "horizontal"}
                    onChange={(event) =>
                      update(
                        target.id,
                        OLED_PORTRAIT_SNIPPETS,
                        event.target.value === "portrait" ? [OLED_PORTRAIT_SNIPPET] : [],
                      )
                    }
                  >
                    <option value="horizontal">{tr("Horizontal (default)")}</option>
                    <option value="portrait">{tr("Vertical · 32×128 (experimental)")}</option>
                  </select>
                </label>
              )}
              {portraitSupported && portrait && layerAvailable && (
                <label>
                  {tr("{0} layer label", tr(target.name))}
                  <select
                    className="field"
                    disabled={!project.options.display}
                    value={
                      snippets.includes(OLED_NUMBER_SNIPPET)
                        ? "number"
                        : snippets.includes(OLED_NAME_NUMBER_SNIPPET)
                          ? "both"
                          : "name"
                    }
                    onChange={(event) =>
                      update(
                        target.id,
                        [OLED_NUMBER_SNIPPET, OLED_NAME_NUMBER_SNIPPET],
                        event.target.value === "number"
                          ? [OLED_NUMBER_SNIPPET]
                          : event.target.value === "both"
                            ? [OLED_NAME_NUMBER_SNIPPET]
                            : [],
                      )
                    }
                  >
                    <option value="name">{tr("Layer name")}</option>
                    <option value="number">{tr("Layer number")}</option>
                    <option value="both">{tr("Name, then number below")}</option>
                  </select>
                </label>
              )}
              {portraitSupported && portrait && !layerAvailable && (
                <span className="hint">{tr("This peripheral shows connection and battery.")}</span>
              )}
              <label key={target.id}>
                <input
                  type="checkbox"
                  disabled={!project.options.display}
                  checked={
                    !!project.buildTargets
                      ?.find((t) => t.targetId === target.id)
                      ?.snippets?.includes(OLED_ROTATION_SNIPPET)
                  }
                  onChange={(event) =>
                    update(
                      target.id,
                      [OLED_ROTATION_SNIPPET],
                      event.target.checked ? [OLED_ROTATION_SNIPPET] : [],
                    )
                  }
                />
                {portrait
                  ? tr("Invert {0} vertical OLED", tr(target.name))
                  : tr("Rotate {0} OLED 180°", tr(target.name))}
              </label>
            </div>
          );
        })}
      </div>
      <div className="hint mt-2">
        {tr("Rebuild and flash the changed half. No pairing reset needed.")}{" "}
        <HelpTip
          text={tr(
            "Vertical uses narrow 14px text and standard ZMK icons. Names and messages scroll only when they do not fit. A normal peripheral cannot show the central's layer; a dongle setup needs status synchronization. The 180° option reverses either layout. Hardware testing is pending.",
          )}
        />
      </div>
    </div>
  );
}
