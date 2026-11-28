import type { Plugin } from "../types/keyboard";

export const OLED_ROTATION_SNIPPET = "zmapflow-oled-flip-180";
export const OLED_PORTRAIT_SNIPPET = "zmapflow-oled-portrait";
export const OLED_NUMBER_SNIPPET = "zmapflow-oled-layer-number";
export const OLED_NAME_NUMBER_SNIPPET = "zmapflow-oled-layer-name-number";
export const OLED_PORTRAIT_SNIPPETS = [
  OLED_PORTRAIT_SNIPPET,
  OLED_NUMBER_SNIPPET,
  OLED_NAME_NUMBER_SNIPPET,
];

export function oledRotationTargets(variant: Plugin["variants"][number] | undefined) {
  if (!variant?.features?.includes("oled-rotate-180")) return [];
  return variant.targets.filter((target) => !target.kind || target.kind === "keyboard");
}
