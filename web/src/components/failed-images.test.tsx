import { fireEvent, render } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import type { ReportEntry } from "@/api/types";
import { Cover } from "./Cover";
import { ReportRow } from "./reports/ReportCard";

vi.mock("@/context/app-context", () => ({ useApp: () => ({ guest: false }) }));

const src = (root: HTMLElement) =>
  root.querySelector("img")?.getAttribute("src") ?? null;

describe("an image that failed", () => {
  it("does not hide the next one of the same cover", () => {
    const cover = (url: string) => (
      <Cover images={[{ url, width: 64, height: 64 }]} size={48} />
    );
    const view = render(cover("a.jpg"));
    fireEvent.error(view.container.querySelector("img")!);
    expect(src(view.container)).toBeNull();
    view.rerender(cover("b.jpg"));
    expect(src(view.container)).toBe("b.jpg");
  });

  it("does not hide the new cover of a replaced report", () => {
    const row = (coverUrl: string) => (
      <MemoryRouter>
        <ReportRow
          entry={
            {
              id: "1",
              title: "T",
              updatedAt: "2026-01-01T00:00:00Z",
              coverUrl,
            } as ReportEntry
          }
        />
      </MemoryRouter>
    );
    const view = render(row("a.jpg"));
    fireEvent.error(view.container.querySelector("img")!);
    view.rerender(row("b.jpg"));
    expect(src(view.container)).toBe("b.jpg");
  });
});
