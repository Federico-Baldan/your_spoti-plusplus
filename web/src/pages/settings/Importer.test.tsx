import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import Importer from "./Importer";

afterEach(() => vi.restoreAllMocks());

describe("an upload that is under way", () => {
  it("takes no other files: success would drop them unsent", async () => {
    vi.spyOn(api, "imports").mockResolvedValue([]);
    vi.spyOn(api, "importPrivacy").mockReturnValue(new Promise(() => {}));
    const { container } = render(
      <QueryClientProvider client={new QueryClient()}>
        <Importer />
      </QueryClientProvider>,
    );
    const start = await screen.findByRole("button", { name: "Import starten" });
    const input = () =>
      container.querySelector<HTMLInputElement>('input[type="file"]')!;
    fireEvent.change(input(), {
      target: { files: [new File(["[]"], "StreamingHistory0.json")] },
    });
    expect(input()).toBeEnabled();
    fireEvent.click(start);
    expect(input()).toBeDisabled();
  });
});

describe("an import that waits for Spotify's limit", () => {
  it("says until when instead of looking stuck", async () => {
    vi.spyOn(api, "imports").mockResolvedValue([
      {
        _id: "1",
        createdAt: "2026-01-01T10:00:00Z",
        type: "privacy",
        status: "progress",
        current: 3,
        total: 10,
        waitingUntil: "2026-01-02T10:00:00Z",
      },
    ]);
    render(
      <QueryClientProvider client={new QueryClient()}>
        <Importer />
      </QueryClientProvider>,
    );
    expect(await screen.findByText(/Anfragelimit/)).toBeInTheDocument();
  });
});
