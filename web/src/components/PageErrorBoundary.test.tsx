import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PageErrorBoundary } from "./PageErrorBoundary";

function Broken(): never {
  throw new Error("chunk gone");
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("PageErrorBoundary", () => {
  it("shows the message for the broken page only", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const view = render(
      <PageErrorBoundary path="/a">
        <Broken />
      </PageErrorBoundary>,
    );
    expect(screen.getByRole("alert")).toBeInTheDocument();
    view.rerender(
      <PageErrorBoundary path="/b">
        <p>other page</p>
      </PageErrorBoundary>,
    );
    expect(screen.getByText("other page")).toBeInTheDocument();
    view.rerender(
      <PageErrorBoundary path="/c">
        <Broken />
      </PageErrorBoundary>,
    );
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });
});
