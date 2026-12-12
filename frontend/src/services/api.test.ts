import { beforeEach, expect, it, vi } from "vitest";
import * as go from "../../wailsjs/go/main/App";
import { api } from "./api";
import { useAppPreferences } from "../i18n";
import { BrowserOpenURL } from "../../wailsjs/runtime/runtime";
import { firmware, models } from "../../wailsjs/go/models";
import { fixture } from "../test/fixtures";
vi.mock("../../wailsjs/runtime/runtime", () => ({ BrowserOpenURL: vi.fn() }));
vi.mock("../../wailsjs/go/main/App", async (original) => ({
  ...(await original<typeof import("../../wailsjs/go/main/App")>()),
  SetAppLanguage: vi.fn(),
  ExportFirmware: vi.fn(),
  StartBuild: vi.fn(),
  SaveAndBuild: vi.fn(),
}));
beforeEach(() => {
  vi.clearAllMocks();
  useAppPreferences.setState({ locale: "en" });
});

it.each(["build", "saveAndBuild"] as const)(
  "sets the download consent language before %s",
  async (method) => {
    useAppPreferences.getState().setLocale("pt-BR");
    let ready!: () => void;
    vi.mocked(go.SetAppLanguage).mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          ready = resolve;
        }),
    );
    vi.mocked(go.StartBuild).mockResolvedValue(firmware.Build.createFrom({}));
    vi.mocked(go.SaveAndBuild).mockResolvedValue(models.Project.createFrom(fixture().project));
    const result = method === "build" ? api.build() : api.saveAndBuild(fixture().project);
    expect(go.SetAppLanguage).toHaveBeenCalledWith("pt-BR");
    expect(go.StartBuild).not.toHaveBeenCalled();
    expect(go.SaveAndBuild).not.toHaveBeenCalled();
    ready();
    await result;
    expect(method === "build" ? go.StartBuild : go.SaveAndBuild).toHaveBeenCalledTimes(1);
  },
);
it("sets native dialog language before opening a file selector", async () => {
  useAppPreferences.getState().setLocale("pt-BR");
  let ready!: () => void;
  vi.mocked(go.SetAppLanguage).mockImplementation(
    () =>
      new Promise<void>((resolve) => {
        ready = resolve;
      }),
  );
  vi.mocked(go.ExportFirmware).mockResolvedValue("/tmp/firmware");
  const result = api.exportFirmware("build");
  expect(go.SetAppLanguage).toHaveBeenCalledWith("pt-BR");
  expect(go.ExportFirmware).not.toHaveBeenCalled();
  ready();
  expect(await result).toBe("/tmp/firmware");
  expect(go.ExportFirmware).toHaveBeenCalledWith("build");
});

it("opens only the fixed project and maintainer support pages", () => {
  api.openCommunityPage("star");
  api.openCommunityPage("donation");
  expect(vi.mocked(BrowserOpenURL).mock.calls).toEqual([
    ["https://github.com/Henriquex25/Z-MapFlow"],
    ["https://www.buymeacoffee.com/henriquemiranda"],
  ]);
});
