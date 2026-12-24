import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import AllStats from "./AllStats";

const interval = {
  start: new Date("2026-02-01T00:00:00Z"),
  end: new Date("2026-03-01T00:00:00Z"),
  timesplit: "day",
};
const user = { settings: {} };
vi.mock("@/context/app-context", () => ({
  useApp: () => ({
    interval,
    intervalDetail: { type: "preset", name: "month" },
    user,
    guest: false,
  }),
  useUser: () => user,
}));
vi.mock("@/components/PageHeader", () => ({ PageHeader: () => null }));
vi.mock("@/components/charts/IntervalLineCard", () => ({
  IntervalLineCard: () => null,
}));
vi.mock("@/components/charts/TrendTile", () => ({ TrendTile: () => null }));

afterEach(() => vi.restoreAllMocks());

describe("All stats when the period before cannot be loaded", () => {
  it("claims no change for the figures it cannot compare", async () => {
    // Only the plays and artists of the period before fail.
    const answer = (start: Date) =>
      start < interval.start
        ? Promise.reject(new ApiError(500, "BOOM", "boom"))
        : Promise.resolve([{ _id: null, count: 40, differents: 4 }]);
    vi.spyOn(api, "songsPer").mockImplementation(answer as never);
    vi.spyOn(api, "differentArtistsPer").mockImplementation(answer as never);
    vi.spyOn(api, "timePer").mockResolvedValue([
      { _id: null, count: 3_600_000 },
    ] as never);
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <MemoryRouter>
          <AllStats />
        </MemoryRouter>
      </QueryClientProvider>,
    );
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    const tile = (name: RegExp) => screen.getByRole("tab", { name });
    await vi.waitFor(() => expect(tile(/Wiedergaben/)).toHaveTextContent("40"));
    expect(tile(/Wiedergaben/)).not.toHaveTextContent("100");
    expect(tile(/Künstler/)).not.toHaveTextContent("100");
    // The time of both periods is known: its change stays.
    expect(tile(/Hörzeit/)).toHaveTextContent("gleich viel");
  });
});
