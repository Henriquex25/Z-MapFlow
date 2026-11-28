import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import ReleaseNotes from "./ReleaseNotes";
import { api } from "../services/api";

vi.mock("../services/api", () => ({ api: { openReleaseLink: vi.fn() } }));
const page = "https://github.com/Henriquex25/Z-MapFlow/releases/tag/v0.4.0";
beforeEach(() => vi.clearAllMocks());

it("renders GitHub-style release headings, lists, tables, tasks and code", () => {
  render(
    <ReleaseNotes
      releasePage={page}
      notes={`<!-- Release notes generated using configuration -->
## What's Changed

### Improvements
- **Vertical OLED** and *spacing*
- ~~Old wording~~ with \`CONFIG_ZMK_DISPLAY\`

1. Download
2. Install

| Platform | Status |
| --- | --- |
| Linux | Supported |
| Windows | Experimental |

- [x] Linux build
- [ ] macOS build

> Save your project first.

\`\`\`sh
./install.sh
\`\`\`

**Full Changelog**: https://github.com/Henriquex25/Z-MapFlow/compare/v0.3.4...v0.4.0`}
    />,
  );
  expect(screen.getByRole("heading", { name: "What's Changed" })).toBeVisible();
  expect(screen.getByText("Vertical OLED").tagName).toBe("STRONG");
  expect(screen.getByText("spacing").tagName).toBe("EM");
  expect(screen.getByText("Old wording").tagName).toBe("DEL");
  expect(screen.getByText("CONFIG_ZMK_DISPLAY").tagName).toBe("CODE");
  expect(screen.getByRole("cell", { name: "Experimental" })).toBeVisible();
  expect(screen.getByText("Download").closest("ol")).toBeInTheDocument();
  expect(screen.getAllByRole("checkbox")[0]).toBeChecked();
  expect(screen.getAllByRole("checkbox").every((box) => box.hasAttribute("disabled"))).toBe(true);
  expect(screen.getByText("Save your project first.").closest("blockquote")).toBeInTheDocument();
  expect(screen.getByText("./install.sh").closest("pre")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /github.com.*compare/ })).toHaveAttribute(
    "href",
    "https://github.com/Henriquex25/Z-MapFlow/compare/v0.3.4...v0.4.0",
  );
  expect(screen.queryByText(/Release notes generated/)).not.toBeInTheDocument();
});

it("opens web links externally, resolves relative release links and preserves footnotes", () => {
  render(
    <ReleaseNotes
      releasePage={page}
      notes={`[Pull request](/Henriquex25/Z-MapFlow/pull/14)

[Docs](https://henriquex25.github.io/Z-MapFlow/)

Details[^1].

[^1]: More context.`}
    />,
  );
  const link = screen.getByRole("link", { name: "Pull request" });
  expect(link).toHaveAttribute("href", "https://github.com/Henriquex25/Z-MapFlow/pull/14");
  expect(fireEvent.click(link)).toBe(false);
  expect(api.openReleaseLink).toHaveBeenCalledWith(
    "https://github.com/Henriquex25/Z-MapFlow/pull/14",
  );
  expect(screen.getByRole("link", { name: "Docs" })).toHaveAttribute("rel", "noopener noreferrer");
  expect(screen.getByRole("link", { name: "1" })).toHaveAttribute("href", "#user-content-fn-1");
});

it("ignores raw HTML and script/file/data URLs while retaining readable content", () => {
  const { container } = render(
    <ReleaseNotes
      releasePage={page}
      notes={`## Safe content

<script>window.compromised = true</script>

<iframe src="https://example.com"></iframe>

[Run](javascript:alert%281%29)
[Local](file:///etc/passwd)
[Payload](data:text/html,payload)
![Preview](https://example.com/preview.png)
![Blocked image](data:image/svg+xml,payload)

\`<script>code sample</script>\``}
    />,
  );
  expect(screen.getByRole("heading", { name: "Safe content" })).toBeVisible();
  expect(container.querySelector("script, iframe")).toBeNull();
  expect(screen.queryByRole("link")).not.toBeInTheDocument();
  expect(screen.getByText("Run")).toBeVisible();
  expect(screen.getByText("<script>code sample</script>").tagName).toBe("CODE");
  expect(screen.getByRole("img", { name: "Preview" })).toHaveAttribute("loading", "lazy");
  expect(screen.queryByRole("img", { name: "Blocked image" })).not.toBeInTheDocument();
  expect(api.openReleaseLink).not.toHaveBeenCalled();
});

it("updates the body and relative-link base when a different release is shown", () => {
  const { rerender } = render(<ReleaseNotes releasePage={page} notes="## First release" />);
  rerender(
    <ReleaseNotes
      releasePage="https://github.com/example/project/releases/tag/v2.0.0"
      notes={"## Next release\n\n[Changes](#changes)"}
    />,
  );
  expect(screen.queryByRole("heading", { name: "First release" })).not.toBeInTheDocument();
  expect(screen.getByRole("heading", { name: "Next release" })).toBeVisible();
  expect(screen.getByRole("link", { name: "Changes" })).toHaveAttribute(
    "href",
    "https://github.com/example/project/releases/tag/v2.0.0#changes",
  );
});
