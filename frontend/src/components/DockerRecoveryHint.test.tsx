import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { DockerRecoveryHint } from "./DockerRecoveryHint";
import { api } from "../services/api";
import { fixture } from "../test/fixtures";
import type { CompilationState } from "../types/keyboard";

vi.mock("../services/api", () => ({ api: { compilationStatus: vi.fn() } }));
const available: CompilationState = {
  busy: false,
  provider: "docker",
  environmentId: "",
  package: {
    id: "catalog",
    platform: "linux/amd64",
    zmkRevision: "revision",
    boards: [],
    toolchainId: "tools",
    published: false,
    source: { url: "https://example.invalid/catalog", sha256: "catalog" },
    downloadBytes: 10,
    unpackedBytes: 20,
  },
  store: { profiles: [], components: [], cacheBytes: 0, pendingWorkspaces: 0 },
  operation: { action: "", status: "", error: "", progress: { stage: "", bytes: 0, total: 0 } },
};
beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(api.compilationStatus).mockResolvedValue(available);
});

it("offers compatible integrated compilation without changing preferences or starting a build", async () => {
  const { project } = fixture();
  const before = JSON.stringify(project);
  const open = vi.fn();
  render(
    <DockerRecoveryHint project={project} error="daemon socket diagnostic" onOpenSettings={open} />,
  );
  const button = await screen.findByRole("button", { name: "Compiler settings" });
  expect(screen.getByRole("status")).toHaveTextContent("try Integrated (experimental)");
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  expect(screen.getByText("daemon socket diagnostic")).not.toBeVisible();
  fireEvent.click(button);
  expect(open).toHaveBeenCalledOnce();
  expect(JSON.stringify(project)).toBe(before);
  fireEvent.click(screen.getByText("Technical details"));
  expect(screen.getByText("daemon socket diagnostic")).toBeVisible();
});

it("does not recommend an incompatible compiler and explains why on demand", async () => {
  vi.mocked(api.compilationStatus).mockResolvedValue({
    ...available,
    package: undefined,
    unsupported: "ZMK Studio requires Docker",
  });
  render(
    <DockerRecoveryHint
      project={fixture().project}
      error="Docker unavailable"
      onOpenSettings={vi.fn()}
    />,
  );
  const help = await screen.findByRole("button", { name: "Help" });
  expect(screen.queryByRole("button", { name: "Compiler settings" })).not.toBeInTheDocument();
  expect(screen.getByRole("status")).toHaveTextContent("Start Docker and try again.");
  fireEvent.focus(help);
  expect(await screen.findByRole("tooltip")).toHaveTextContent("ZMK Studio requires Docker");
});

it("keeps Docker recovery usable when compatibility lookup fails", async () => {
  vi.mocked(api.compilationStatus).mockRejectedValue(new Error("preferences unavailable"));
  render(<DockerRecoveryHint project={fixture().project} error="socket unavailable" />);
  await waitFor(() => expect(api.compilationStatus).toHaveBeenCalled());
  expect(screen.getByRole("status")).toHaveTextContent("Start Docker and try again.");
  expect(screen.queryByText(/try Integrated/)).not.toBeInTheDocument();
});
