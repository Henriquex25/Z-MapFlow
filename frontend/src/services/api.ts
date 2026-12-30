import { useAppPreferences } from "../i18n/preferences";
import * as go from "../../wailsjs/go/main/App";
import { models } from "../../wailsjs/go/models";
import type {
  Project,
  Build,
  Session,
  Plugin,
  FlashPlan,
  CompilationState,
  SettingsImportResult,
} from "../types/keyboard";
import { BrowserOpenURL, EventsOn } from "../../wailsjs/runtime/runtime";
export type FlashProgress = {
  buildId: string;
  targetId: string;
  stage: "checking" | "opening" | "copying" | "syncing" | "closing";
  written: number;
  total: number;
};
const model = (p: Project) => models.Project.createFrom(p);
export type CommunityKind = "star" | "donation";
export const communityLinks = {
  star: "https://github.com/Henriquex25/Z-MapFlow",
  donation: "https://www.buymeacoffee.com/henriquemiranda",
} as const;
async function native<T>(run: () => Promise<T>): Promise<T> {
  await go.SetAppLanguage(useAppPreferences.getState().locale);
  return run();
}
export const api = {
  compilationStatus: (p: Project): Promise<CompilationState> => go.GetCompilationStatus(model(p)),
  setCompilationProvider: (provider: string, p: Project) =>
    go.SetCompilationProvider(provider, model(p)),
  environmentAction: (action: string, p: Project, fromFolder = false) =>
    native(() => go.StartEnvironmentAction(action, model(p), fromFolder)),
  cancelEnvironmentAction: go.CancelEnvironmentAction,
  listDiagnosticPorts: go.ListDiagnosticPorts,
  getDiagnostics: go.GetDiagnostics,
  startDiagnostics: go.StartDiagnostics,
  stopDiagnostics: go.StopDiagnostics,
  clearDiagnostics: go.ClearDiagnostics,
  exportDiagnostics: () => native(() => go.ExportDiagnostics()),
  getFlashGuidance: go.GetFlashGuidance,
  forgetFlashGuidance: go.ForgetFlashGuidance,
  sleepTimeoutMilliseconds: go.SleepTimeoutMilliseconds,
  communityStatus: go.GetCommunityStatus,
  recordCommunityMinute: go.RecordCommunityMinute,
  dismissCommunityPrompt: go.DismissCommunityPrompt,
  openCommunityPage: (kind: CommunityKind) => BrowserOpenURL(communityLinks[kind]),
  findLanguageHeaders: () =>
    BrowserOpenURL("https://github.com/joelspadin/zmk-locale-generator/releases/latest"),
  appInfo: go.GetAppInfo,
  checkUpdates: go.CheckForUpdates,
  updateProgress: go.GetUpdateProgress,
  installUpdate: go.InstallUpdate,
  openReleaseLink: (url: string) => {
    const parsed = new URL(url);
    if (parsed.protocol === "https:" || parsed.protocol === "http:") BrowserOpenURL(parsed.href);
  },
  load: (): Promise<Session> => go.LoadProject(),
  newProject: (id: string): Promise<Session> => go.NewProject(id),
  plugins: (): Promise<Plugin[]> => go.ListPlugins(),
  save: (p: Project): Promise<Project> => go.SaveProject(model(p)),
  saveAndBuild: (p: Project): Promise<Project> => native(() => go.SaveAndBuild(model(p))),
  build: () => native(() => go.StartBuild()),
  status: (): Promise<Build | null> => go.GetBuildStatus(),
  cancelBuild: go.CancelBuild,
  listBuilds: go.ListBuilds,
  getBuild: (id: string): Promise<Build> => go.GetBuild(id),
  preview: (p: Project) => go.PreviewSources(model(p)),
  importProject: (pluginId = "", variantId = ""): Promise<Session> =>
    native(() => go.ImportProject(pluginId, variantId)),
  importHeaders: () => native(() => go.ImportHeaders()),
  exportSettings: (p: Project) =>
    native(() => go.ExportSettings(model(p), useAppPreferences.getState().locale)),
  importSettings: (p: Project): Promise<SettingsImportResult> =>
    native(() => go.ImportSettings(model(p), useAppPreferences.getState().locale)),
  exportKeymap: (p: Project) => native(() => go.ExportKeymap(model(p))),
  exportFirmware: (id: string) => native(() => go.ExportFirmware(id)),
  volumes: go.FindBootloaders,
  selectVolume: (id: string) => native(() => go.SelectBootloader(id)),
  flash: go.FlashFirmware,
  flashDevice: go.FlashDevice,
  restartFlashGuide: (buildId: string): Promise<FlashPlan> => go.RestartFlashGuide(buildId),
  setFlashMode: (buildId: string, cleanup: boolean, acceptRisk = false): Promise<FlashPlan> =>
    go.SetFlashMode(buildId, cleanup, acceptRisk),
  prepareFlashDevice: (buildId: string, deviceId: string, cleanup: boolean): Promise<FlashPlan> =>
    go.PrepareFlashDevice(buildId, deviceId, cleanup),
  getFlashPlan: (buildId: string): Promise<FlashPlan> => go.GetFlashPlan(buildId),
  undoFlashSetupSelection: (buildId: string): Promise<FlashPlan> =>
    go.UndoFlashSetupSelection(buildId),
  setInstalledTopology: (buildId: string, variantId: string): Promise<FlashPlan> =>
    go.SetInstalledTopology(buildId, variantId),
  skipRetiredReset: (buildId: string, deviceId: string): Promise<FlashPlan> =>
    go.SkipRetiredReset(buildId, deviceId),
  setResetController: (buildId: string, deviceId: string, controller: string): Promise<FlashPlan> =>
    go.SetResetController(buildId, deviceId, controller),
  reportExternalFlash: (buildId: string): Promise<FlashPlan> => go.ReportExternalFlash(buildId),
  acknowledgeBootloaderReturn: (buildId: string, receiptId: string): Promise<FlashPlan> =>
    go.AcknowledgeBootloaderReturn(buildId, receiptId),
  acknowledgeFlash: (buildId: string, receiptId: string): Promise<FlashPlan> =>
    go.AcknowledgeFlash(buildId, receiptId),
  onFlashProgress: (callback: (progress: FlashProgress) => void) =>
    EventsOn("firmware:flash", callback),
};
