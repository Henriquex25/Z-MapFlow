import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { CompilationSettings } from "./CompilationSettings";
import { api } from "../services/api";
import { fixture } from "../test/fixtures";
import { useKeyboardStore } from "../store/useKeyboardStore";
import { useAppPreferences } from "../i18n";
import type { CompilationState } from "../types/keyboard";

vi.mock("../services/api", () => ({
  api: {
    compilationStatus: vi.fn(),
    setCompilationProvider: vi.fn(),
    environmentAction: vi.fn(),
    cancelEnvironmentAction: vi.fn(),
  },
}));
let state: CompilationState;
beforeEach(() => {
  vi.clearAllMocks();
  useAppPreferences.setState({ locale: "en" });
  useKeyboardStore.getState().initialize(fixture());
  state = {
    busy: false,
    provider: "docker",
    environmentId: "",
    package: {
      id: "catalog",
      platform: "linux/amd64",
      zmkRevision: "1234567890123",
      boards: [],
      toolchainId: "tools",
      published: false,
      source: { url: "https://example.invalid/catalog.json", sha256: "catalog" },
      downloadBytes: 607 * (1 << 20),
      unpackedBytes: 1.5 * (1 << 30),
    },
    store: { profiles: [], components: [], cacheBytes: 0, pendingWorkspaces: 0 },
    operation: {
      action: "",
      status: "",
      error: "",
      progress: { stage: "", component: "", bytes: 0, total: 0 },
    },
  };
  vi.mocked(api.compilationStatus).mockImplementation(async () => structuredClone(state));
  vi.mocked(api.setCompilationProvider).mockImplementation(async (provider) => {
    state.provider = provider;
    state.environmentId = "catalog";
  });
  vi.mocked(api.environmentAction).mockResolvedValue();
  vi.mocked(api.cancelEnvironmentAction).mockImplementation(async () => {
    state.busy = false;
    state.operation.status = "cancelled";
    state.operation.error = "Environment preparation cancelled.";
  });
});

it("keeps compiler preferences separate from project edits and explains unpublished packages", async () => {
  const before = JSON.stringify(useKeyboardStore.getState().project);
  render(<CompilationSettings />);
  const select = screen.getByRole("combobox", { name: "Build method" });
  await waitFor(() => expect(select).toBeEnabled());
  expect(select).toHaveValue("docker");
  fireEvent.change(select, { target: { value: "native" } });
  expect(await screen.findByText("Compiler not installed")).toBeVisible();
  expect(
    screen.getByText("Experimental compiler. Docker is recommended for broader compatibility."),
  ).toBeVisible();
  expect(screen.getByText(/Automatic download is not available in this prototype/)).toBeVisible();
  expect(screen.getByText("607 MiB")).toBeVisible();
  expect(screen.queryByText(/Docker remains the default/)).not.toBeInTheDocument();
  const details = screen.getByText("Compiler details").closest("details")!;
  expect(details).not.toHaveAttribute("open");
  expect(screen.getByText("catalog")).not.toBeVisible();
  fireEvent.click(screen.getByText("Compiler details"));
  expect(details).toHaveAttribute("open");
  expect(screen.getByText("catalog")).toBeVisible();
  expect(screen.queryByRole("button", { name: "Download and prepare" })).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Install local packages" }));
  await waitFor(() =>
    expect(api.environmentAction).toHaveBeenCalledWith(
      "install",
      useKeyboardStore.getState().project,
      true,
    ),
  );
  expect(JSON.stringify(useKeyboardStore.getState().project)).toBe(before);
});

it("shows byte progress, prevents competing operations and cancels preparation", async () => {
  state.provider = "native";
  state.busy = true;
  state.operation = {
    action: "install",
    status: "running",
    error: "",
    progress: {
      stage: "download",
      component: "sdk",
      bytes: 50 * (1 << 20),
      total: 100 * (1 << 20),
    },
  };
  render(<CompilationSettings />);
  expect(
    await screen.findByRole("progressbar", { name: "Environment preparation" }),
  ).toHaveAttribute("value", String(50 * (1 << 20)));
  expect(screen.getByRole("combobox", { name: "Build method" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Install local packages" })).toBeDisabled();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("Environment preparation cancelled.");
  expect(api.cancelEnvironmentAction).toHaveBeenCalledTimes(1);
});

it("confirms removal and allows backing out without touching the environment", async () => {
  state.provider = "native";
  state.store.profiles = [
    {
      id: "catalog",
      platform: "linux/amd64",
      zmkRevision: "revision",
      state: "ready",
      unpackedBytes: 100,
    },
  ];
  render(<CompilationSettings />);
  await screen.findByText("Compiler installed");
  fireEvent.click(screen.getByRole("button", { name: "Remove compiler" }));
  let dialog = screen.getByRole("dialog");
  expect(within(dialog).getByText(/Your projects and firmware history are kept/)).toBeVisible();
  fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
  expect(api.environmentAction).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Remove compiler" }));
  dialog = screen.getByRole("dialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Remove compiler" }));
  await waitFor(() =>
    expect(api.environmentAction).toHaveBeenCalledWith(
      "remove",
      useKeyboardStore.getState().project,
      false,
    ),
  );
});

it("keeps Docker available when the selected keyboard has no native package", async () => {
  state.package = undefined;
  state.unsupported =
    "No integrated environment supports this keyboard, ZMK revision and operating system. Use Docker.";
  render(<CompilationSettings />);
  await screen.findByText(state.unsupported);
  expect(screen.getByRole("option", { name: "Integrated (experimental)" })).toBeDisabled();
  expect(screen.getByRole("combobox", { name: "Build method" })).toBeEnabled();
});

it("can clean up a cancelled partial installation without requiring a completed profile", async () => {
  state.provider = "native";
  state.store.cacheBytes = 50 * (1 << 20);
  state.store.components = [
    {
      id: "runtime",
      kind: "runtime",
      references: [],
      unpackedBytes: 400 * (1 << 20),
      state: "unreferenced",
    },
  ];
  render(<CompilationSettings />);
  await screen.findByText("Compiler not installed");
  expect(screen.getByRole("button", { name: "Verify compiler" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Remove compiler" })).toBeEnabled();
  fireEvent.click(screen.getByRole("button", { name: "Clear build cache" }));
  const dialog = screen.getByRole("dialog");
  fireEvent.keyDown(dialog, { key: "Escape" });
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  expect(api.environmentAction).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Clear build cache" }));
  fireEvent.click(
    within(screen.getByRole("dialog")).getByRole("button", { name: "Clear build cache" }),
  );
  await waitFor(() =>
    expect(api.environmentAction).toHaveBeenCalledWith(
      "clear-cache",
      useKeyboardStore.getState().project,
      false,
    ),
  );
});

it("recovers from a temporary status failure without keeping a stale error", async () => {
  vi.mocked(api.compilationStatus).mockRejectedValueOnce(new Error("Offline"));
  render(<CompilationSettings />);
  expect(await screen.findByRole("alert")).toHaveTextContent("Offline");
  await waitFor(
    () => expect(screen.getByRole("combobox", { name: "Build method" })).toBeEnabled(),
    { timeout: 2000 },
  );
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
});

it("offers automatic package installation without a folder picker when packages are published", async () => {
  state.provider = "native";
  state.package!.published = true;
  render(<CompilationSettings />);
  await screen.findByText("Compiler not installed");
  expect(screen.queryByRole("button", { name: "Install local packages" })).not.toBeInTheDocument();
  expect(screen.queryByText(/Automatic download is not available/)).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Download and prepare" }));
  await waitFor(() =>
    expect(api.environmentAction).toHaveBeenCalledWith(
      "install",
      useKeyboardStore.getState().project,
      false,
    ),
  );
});

it("requires a compatible method when reopening an unsupported project with an integrated preference", async () => {
  state.provider = "native";
  state.package = undefined;
  state.unsupported =
    "The integrated compiler does not yet support ZMK Studio or nanopb builds. Use Docker.";
  const before = JSON.stringify(useKeyboardStore.getState().project);
  render(<CompilationSettings />);
  const option = await screen.findByRole("option", { name: "Choose a compatible build method" });
  const select = screen.getByRole("combobox", { name: "Build method" });
  expect(select).toHaveValue("");
  expect(select).toHaveAttribute("aria-invalid", "true");
  expect(option).toBeDisabled();
  expect(screen.getByRole("option", { name: "Integrated (experimental)" })).toBeDisabled();
  expect(select).toHaveAccessibleDescription(state.unsupported);
  expect(api.setCompilationProvider).not.toHaveBeenCalled();
  expect(JSON.stringify(useKeyboardStore.getState().project)).toBe(before);
  fireEvent.change(select, { target: { value: "docker" } });
  await waitFor(() => expect(select).toHaveValue("docker"));
  expect(select).not.toHaveAttribute("aria-invalid");
  expect(api.setCompilationProvider).toHaveBeenCalledWith(
    "docker",
    useKeyboardStore.getState().project,
  );
});

it("replaces completed download progress with measured extraction and active preparation", async () => {
  state.provider = "native";
  state.busy = true;
  state.operation = {
    action: "install",
    status: "running",
    error: "",
    progress: { stage: "download", component: "runtime", bytes: 100, total: 100 },
  };
  render(<CompilationSettings />);
  const progress = await screen.findByRole("progressbar", { name: "Environment preparation" });
  expect(progress).toHaveAttribute("value", "100");
  state.operation.progress = { stage: "extract", component: "runtime", bytes: 50, total: 200 };
  await screen.findByText(/^Installing compiler packages/);
  expect(progress).toHaveAttribute("value", "50");
  expect(progress).toHaveAttribute("max", "200");
  state.operation.progress = { stage: "workspace", component: "build", bytes: 0, total: 0 };
  await screen.findByText(/^Preparing compiler workspace/);
  expect(progress).not.toHaveAttribute("value");
  expect(progress).toHaveClass("compiler-preparation-progress");
});
