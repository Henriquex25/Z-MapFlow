import { tr } from "../i18n";
import { create } from "zustand";
import type { Project, Plugin, Session, ILayer, IKeyAction } from "../types/keyboard";
import { uid } from "../types/keyboard";
import { validateBinding } from "../utils/bindingValidation";
import { normalizeBinding } from "../utils/bindingParameters";

const clone = <T>(v: T): T => structuredClone(v);
const canonical = (source: Project): Project => {
  const p = clone(source);
  if (!p.layout || !Array.isArray(p.layout.layers) || p.layout.layers.length === 0) {
    throw new Error(tr("The imported project does not contain valid layers."));
  }
  if (p.schemaVersion === 1) {
    p.schemaVersion = 2;
    const legacy = {
      tappingTermMs: p.options.tappingTermMs,
      quickTapMs: p.options.quickTapMs,
      flavor: p.options.flavor,
    };
    p.options.modTap = { ...legacy };
    p.options.layerTap = { ...legacy };
  }
  p.options.modTap ??= { tappingTermMs: 200, quickTapMs: -1, flavor: "hold-preferred" };
  p.options.layerTap ??= { tappingTermMs: 200, quickTapMs: -1, flavor: "tap-preferred" };
  p.layout.macros ??= [];
  p.layout.combos ??= [];
  p.layout.behaviors ??= [];
  p.layout.conditionalLayers ??= [];
  p.layout.inputProcessors ??= [];
  p.layout.layers.forEach((l) => {
    l.sensors ??= [];
  });
  p.layout.behaviors.forEach((b) => {
    b.bindings ??= [];
    b.holdTriggerPositions ??= [];
  });
  p.layout.macros.forEach((m) => {
    m.steps ??= [];
  });
  p.layout.conditionalLayers.forEach((c) => {
    c.ifLayerIds ??= [];
  });
  p.layout.inputProcessors.forEach((c) => {
    c.layerIds ??= [];
    c.bindings ??= [];
  });
  p.layout.combos.forEach((c) => {
    c.positions ??= [];
    c.layerIds ??= [];
  });
  return p;
};
export const layerReference = (id: string) => `@{${id}}`;
// Match Go's optional defaults when comparing snapshots. Wails may omit zero
// values in a save response; that must not leave a saved project marked dirty.
export const content = (source: Project) => {
  const p = canonical(source);
  p.revision = "";
  p.savedAt = "";
  p.preamble ??= "";
  p.extraDts ??= "";
  p.extraConfig ??= "";
  p.headers ??= {};
  p.buildTargets ??= [];
  p.buildTargets.forEach((t) => {
    t.snippets ??= [];
    t.cmakeArgs ??= [];
  });
  p.options.rgbUnderglow ??= false;
  p.options.backlight ??= false;
  p.options.softOff ??= false;
  p.options.peripheralStatusSync ??= false;
  p.layout.layers.forEach((l) =>
    l.sensors.forEach((s) => {
      s.inherited ??= false;
      s.triggersPerRotation ??= 0;
    }),
  );
  p.layout.macros.forEach((m) => {
    m.parameterCount ??= 0;
    m.parameters ??= [];
  });
  p.layout.behaviors.forEach((b) => {
    b.retroTap ??= false;
    b.holdWhileUndecided ??= false;
    b.holdWhileUndecidedLinger ??= false;
    b.children ??= "";
    b.compatible ??= "";
    b.target ??= "";
    b.parameterCount ??= 0;
    b.parameters ??= [];
    b.properties ??= {};
  });
  return JSON.stringify(p, (_, value: unknown) => {
    if (value && typeof value === "object" && !Array.isArray(value)) {
      const object = value as Record<string, unknown>;
      return Object.fromEntries(
        Object.keys(object)
          .sort()
          .map((key) => [key, object[key]]),
      );
    }
    return value;
  });
};
export const isDirty = (p: Project | null, saved: Project | null) =>
  !!p && (!saved || content(p) !== content(saved));
export function displayCode(code: string, p: Project | null) {
  return code.replace(/@\{([a-z][a-z0-9_]*)\}/g, (_, id: string) => {
    const index = p?.layout.layers.findIndex((l) => l.id === id) ?? -1;
    return index < 0 ? "?" : String(index);
  });
}
type ImportBaseline = {
  project: Project;
  plugin: Plugin;
  savedProject: Project | null;
  initialProject: Project | null;
  template: Project | null;
  activeLayerId: string;
};
interface State {
  importBaseline: ImportBaseline | null;
  importKeymap: (session: Session) => void;
  project: Project | null;
  savedProject: Project | null;
  initialProject: Project | null;
  template: Project | null;
  plugin: Plugin | null;
  activeLayerId: string;
  error: string;
  draftErrors: Record<string, string>;
  setDraftError: (id: string, error: string) => void;
  selectedAction: IKeyAction | null;
  selectAction: (action: IKeyAction | null) => void;
  initialize: (s: Session) => void;
  markSaved: (p: Project) => void;
  edit: (fn: (draft: Project) => void) => void;
  updateKeyCode: (index: number, code: string) => void;
  updateSensorCode: (id: string, direction: "cw" | "ccw" | "click", code: string) => void;
  setActiveLayer: (id: string) => void;
  undoChanges: () => void;
  addLayer: () => void;
  removeLayer: (index: number) => void;
  resetLayer: (index: number) => void;
  clearLayer: (index: number) => void;
  reorderLayers: (start: number, end: number) => void;
  removeResource: (kind: "macros" | "combos" | "behaviors", id: string) => void;
  cloneResource: (kind: "macros" | "combos" | "behaviors", id: string) => void;
  dismissError: () => void;
}
function codes(p: Project): string[] {
  return [
    ...p.layout.layers.flatMap((l) => [
      ...l.keys.map((k) => k.code),
      ...l.sensors.flatMap((s) => [s.codeCW, s.codeCCW, s.codeClick]),
    ]),
    ...p.layout.macros.flatMap((m) => m.steps.map((s) => s.binding)),
    ...p.layout.combos.map((c) => c.binding),
    ...p.layout.behaviors.flatMap((b) => b.bindings),
    ...p.layout.behaviors.flatMap((b) => Object.values(b.properties ?? {})),
    ...p.layout.behaviors.map((b) => b.children ?? ""),
    ...(p.layout.inputProcessors ?? []).flatMap((c) => c.bindings),
    p.extraDts ?? "",
  ];
}
function syncClick(layer: ILayer, index: number, code: string) {
  const key = layer.keys.find((k) => k.keymapIndex === index);
  if (key) key.code = code;
  const sensor = layer.sensors.find((s) => s.clickKeymapIndex === index);
  if (sensor) sensor.codeClick = code;
}
export const useKeyboardStore = create<State>((set, get) => ({
  importBaseline: null,
  project: null,
  savedProject: null,
  initialProject: null,
  template: null,
  plugin: null,
  activeLayerId: "",
  error: "",
  draftErrors: {},
  setDraftError: (id, error) =>
    set((s) => {
      if ((s.draftErrors[id] ?? "") === error) return s;
      const errors = { ...s.draftErrors };
      if (error) errors[id] = error;
      else delete errors[id];
      return { draftErrors: errors };
    }),
  selectedAction: null,
  selectAction: (action) => {
    const s = get();
    const error = action && s.project ? validateBinding(action.code, s.project, s.plugin) : "";
    if (error) {
      set({ error });
      return;
    }
    set({ selectedAction: action ? clone(action) : null });
  },
  initialize: (s) =>
    set({
      importBaseline: null,
      draftErrors: {},
      project: canonical(s.project),
      savedProject: s.hasSaved ? canonical(s.project) : null,
      initialProject: canonical(s.project),
      template: null,
      plugin: clone(s.plugin),
      activeLayerId: s.project.layout.layers[0].id,
      error: "",
      selectedAction: null,
    }),
  importKeymap: (session) => {
    const s = get();
    if (!s.project || !s.plugin) {
      s.initialize({ ...session, hasSaved: false });
      return;
    }
    // Keep the state from before the first pending import, including edits that
    // had not yet been saved. Imported data never replaces the disk snapshot.
    const baseline =
      s.importBaseline ??
      clone({
        project: s.project,
        plugin: s.plugin,
        savedProject: s.savedProject,
        initialProject: s.initialProject,
        template: s.template,
        activeLayerId: s.activeLayerId,
      });
    set({
      project: canonical(session.project),
      plugin: clone(session.plugin),
      savedProject: s.savedProject,
      initialProject: s.initialProject,
      template: null,
      activeLayerId: session.project.layout.layers[0].id,
      importBaseline: baseline,
      draftErrors: {},
      error: "",
      selectedAction: null,
    });
  },
  // Updating the saved snapshot must not discard edits made while a save was in flight.
  markSaved: (p) =>
    set((s) => ({
      savedProject: canonical(p),
      importBaseline: null,
      project: s.project ? { ...s.project, revision: p.revision, savedAt: p.savedAt } : clone(p),
    })),
  edit: (fn) => {
    const p = get().project;
    if (!p) return;
    const draft = clone(p);
    fn(draft);
    set({ project: draft, error: "" });
  },
  updateKeyCode: (index, code) => {
    const state = get();
    if (!state.project) return;
    const error = validateBinding(code, state.project, state.plugin);
    if (error) {
      set({ error });
      return;
    }
    get().edit((p) => {
      const l = p.layout.layers.find((l) => l.id === get().activeLayerId);
      if (l) syncClick(l, index, normalizeBinding(code, p));
    });
  },
  updateSensorCode: (id, direction, code) => {
    const state = get();
    if (!state.project) return;
    const error = validateBinding(code, state.project, state.plugin);
    if (error) {
      set({ error });
      return;
    }
    get().edit((p) => {
      const l = p.layout.layers.find((l) => l.id === get().activeLayerId),
        s = l?.sensors.find((s) => s.id === id);
      if (!l || !s) return;
      code = normalizeBinding(code, p);
      if (direction === "click") {
        if (s.clickKeymapIndex >= 0) syncClick(l, s.clickKeymapIndex, code);
      } else {
        s.inherited = false;
        if (direction === "cw") s.codeCW = code;
        else s.codeCCW = code;
      }
    });
  },
  setActiveLayer: (id) => {
    if (get().project?.layout.layers.some((l) => l.id === id)) set({ activeLayerId: id });
  },
  undoChanges: () => {
    const s = get();
    if (s.importBaseline) {
      set({
        ...clone(s.importBaseline),
        importBaseline: null,
        draftErrors: {},
        error: "",
        selectedAction: null,
      });
      return;
    }
    const baseline = s.savedProject ?? s.initialProject;
    if (!baseline) return;
    const restored = clone(baseline);
    set({
      project: restored,
      // Pending asynchronous edits must not reapply themselves after discard.
      // Mounted field drafts continue to own their usual validation entries.
      draftErrors: Object.fromEntries(
        Object.entries(s.draftErrors).filter(([id]) => !id.startsWith("pending:")),
      ),
      activeLayerId: restored.layout.layers.some((l) => l.id === s.activeLayerId)
        ? s.activeLayerId
        : restored.layout.layers[0].id,
      error: "",
      selectedAction: null,
    });
  },
  addLayer: () => {
    const s = get();
    if (!s.project || s.project.layout.layers.length >= 32) return;
    const id = uid("layer");
    s.edit((p) => {
      const l = clone(p.layout.layers[0]);
      l.id = id;
      l.name = tr("Layer {0}", p.layout.layers.length);
      l.keys.forEach((k) => (k.code = "&trans"));
      l.sensors.forEach((s) => {
        s.codeCW = "&trans";
        s.codeCCW = "&trans";
        s.inherited = true;
        s.codeClick = s.clickKeymapIndex >= 0 ? "&trans" : "";
      });
      p.layout.layers.push(l);
    });
    set({ activeLayerId: id });
  },
  removeLayer: (index) => {
    const s = get();
    const p = s.project;
    const layer = p?.layout.layers[index];
    if (!p || !layer || p.layout.layers.length <= 1) return;
    const other = clone(p);
    other.layout.layers.splice(index, 1);
    if (
      codes(other).some((c) => c.includes(layerReference(layer.id))) ||
      other.layout.combos.some((c) => c.layerIds.includes(layer.id)) ||
      other.layout.conditionalLayers?.some(
        (c) => c.ifLayerIds.includes(layer.id) || c.thenLayerId === layer.id,
      ) ||
      other.layout.inputProcessors?.some((c) => c.layerIds.includes(layer.id))
    ) {
      set({
        error: tr(
          "Layer “{0}” is used by other actions or combos. Remove those references before deleting it.",
          layer.name,
        ),
      });
      return;
    }
    s.edit((d) => {
      d.layout.layers.splice(index, 1);
    });
    if (s.selectedAction?.code.includes(layerReference(layer.id))) set({ selectedAction: null });
    if (s.activeLayerId === layer.id)
      set({ activeLayerId: other.layout.layers[Math.max(0, index - 1)].id });
  },
  resetLayer: (index) => {
    const s = get();
    const current = s.project?.layout.layers[index];
    if (!current) return;
    const original = s.template?.layout.layers.find((l) => l.id === current.id);
    if (original)
      s.edit((p) => {
        p.layout.layers[index] = {
          ...clone(original),
          id: current.id,
          name: current.name,
        };
      });
    else s.clearLayer(index);
  },
  clearLayer: (index) =>
    get().edit((p) => {
      const l = p.layout.layers[index];
      if (!l) return;
      l.keys.forEach((k) => (k.code = "&trans"));
      l.sensors.forEach((s) => {
        s.codeCW = "&trans";
        s.codeCCW = "&trans";
        s.inherited = true;
        s.codeClick = s.clickKeymapIndex >= 0 ? "&trans" : "";
      });
    }),
  reorderLayers: (start, end) =>
    get().edit((p) => {
      if (start < 0 || end < 0 || start >= p.layout.layers.length || end >= p.layout.layers.length)
        return;
      const [l] = p.layout.layers.splice(start, 1);
      p.layout.layers.splice(end, 0, l);
    }),
  cloneResource: (kind, id) => {
    const current = get().project;
    if (!current) return;
    const source = current.layout[kind].find((resource) => resource.id === id);
    if (!source) return;
    // A target is a global override, not an independently assignable definition.
    if ("target" in source && source.target) {
      set({
        error: tr(
          "Built-in customizations are unique. Create a new behavior definition to use a separate configuration.",
        ),
      });
      return;
    }
    const p = clone(current);
    const resources = [...p.layout.macros, ...p.layout.combos, ...p.layout.behaviors];
    const ids = new Set(
      [
        ...resources,
        ...(p.layout.conditionalLayers ?? []),
        ...(p.layout.inputProcessors ?? []),
      ].map((resource) => resource.id),
    );
    const names = new Set(resources.map((resource) => resource.name));
    const copy = clone(source);
    do {
      copy.id = uid();
    } while (ids.has(copy.id));
    copy.name = tr("{0} (copy)", source.name);
    for (let index = 2; names.has(copy.name); index++) {
      copy.name = tr("{0} (copy {1})", source.name, index);
    }
    // Native subnode labels are global in devicetree, even inside a behavior.
    if ("children" in copy && copy.children) {
      const labels = new Map<string, string>();
      const tokens =
        /"(?:\\.|[^"\\])*"|\/\/[^\n]*|\/\*[\s\S]*?\*\/|\b([a-zA-Z_][a-zA-Z0-9_]*)\s*:(?=\s*(?:[a-zA-Z_][a-zA-Z0-9_]*\s*:\s*)*[a-zA-Z0-9_,.@+\-]+\s*\{)|&([a-zA-Z_][a-zA-Z0-9_]*)/g;
      for (const match of copy.children.matchAll(tokens)) {
        if (match[1]) labels.set(match[1], `${copy.id}_${match[1]}`);
      }
      const rename = (value: string) =>
        value.replace(tokens, (token, label: string | undefined, reference: string | undefined) => {
          if (label && labels.has(label)) return token.replace(label, labels.get(label)!);
          if (reference && labels.has(reference)) return `&${labels.get(reference)}`;
          return token;
        });
      copy.children = rename(copy.children);
      copy.bindings = copy.bindings.map(rename);
      copy.properties = Object.fromEntries(
        Object.entries(copy.properties ?? {}).map(([key, value]) => [key, rename(value)]),
      );
      if (copy.parameters) copy.parameters = copy.parameters.map(rename);
    }
    const index = p.layout[kind].findIndex((resource) => resource.id === id);
    if (kind === "macros")
      p.layout.macros.splice(index + 1, 0, copy as Project["layout"]["macros"][number]);
    else if (kind === "combos")
      p.layout.combos.splice(index + 1, 0, copy as Project["layout"]["combos"][number]);
    else p.layout.behaviors.splice(index + 1, 0, copy as Project["layout"]["behaviors"][number]);
    set({ project: p, error: "" });
  },
  removeResource: (kind, id) => {
    const s = get();
    if (!s.project) return;
    const p = clone(s.project);
    if (kind === "macros") p.layout.macros = p.layout.macros.filter((v) => v.id !== id);
    else if (kind === "combos") p.layout.combos = p.layout.combos.filter((v) => v.id !== id);
    else p.layout.behaviors = p.layout.behaviors.filter((v) => v.id !== id);
    if (
      kind !== "combos" &&
      codes(p).some((c) => new RegExp(`&${id}(?=$|[^a-zA-Z0-9_])`).test(c))
    ) {
      set({
        error: tr("This resource is in use. Remove actions that reference it before deleting it."),
      });
      return;
    }
    set({
      project: p,
      selectedAction: s.selectedAction?.code.split(/\s+/)[0] === `&${id}` ? null : s.selectedAction,
    });
  },
  dismissError: () => set({ error: "" }),
}));
