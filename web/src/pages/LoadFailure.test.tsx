import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import AllStats from "./AllStats";
import Calendar from "./Calendar";
import Podcasts from "./Podcasts";
import StatisticsTab from "./settings/StatisticsTab";

const interval = {
  start: new Date("2026-01-01T00:00:00Z"),
  end: new Date("2026-02-01T00:00:00Z"),
  timesplit: "day",
};
const user = { settings: { blacklistedArtists: ["ar1"] } };
vi.mock("@/context/app-context", () => ({
  useApp: () => ({
    interval,
    intervalDetail: { type: "normalized" },
    user,
    guest: false,
    refreshUser: () => Promise.resolve(),
  }),
  useUser: () => user,
}));
vi.mock("@/components/PageHeader", () => ({
  PageHeader: ({ title }: { title: string }) => <h1>{title}</h1>,
}));
vi.mock("@/components/charts/IntervalLineCard", () => ({
  IntervalLineCard: () => null,
}));
vi.mock("./settings/ReleasesSwitch", () => ({ ReleasesSwitch: () => null }));

afterEach(() => vi.restoreAllMocks());

const fail = () => Promise.reject(new ApiError(500, "BOOM", "boom"));
const wrap = (node: ReactNode) =>
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <MemoryRouter>{node}</MemoryRouter>
    </QueryClientProvider>,
  );
const skeletons = () =>
  document.querySelectorAll('[data-slot="skeleton"], .animate-pulse');

describe("a page whose data cannot be loaded", () => {
  it("All stats shows no zeros", async () => {
    for (const call of ["timePer", "songsPer", "differentArtistsPer"] as const)
      vi.spyOn(api, call).mockImplementation(fail);
    wrap(<AllStats />);
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    const tiles = screen.getAllByRole("tab").map((t) => t.textContent);
    expect(tiles).toHaveLength(4);
    for (const tile of tiles) expect(tile).not.toMatch(/\d/);
  });

  it("Podcasts keeps no placeholder next to the error", async () => {
    for (const call of [
      "podcastSummary",
      "podcastShows",
      "podcastEpisodes",
    ] as const)
      vi.spyOn(api, call).mockImplementation(fail);
    wrap(<Podcasts />);
    expect((await screen.findAllByRole("alert")).length).toBeGreaterThan(0);
    await vi.waitFor(() => expect(skeletons()).toHaveLength(0));
  });

  it("Calendar states nothing it does not know", async () => {
    vi.spyOn(api, "calendar").mockImplementation(fail);
    wrap(<Calendar />);
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(skeletons()).toHaveLength(0);
    expect(screen.queryByText("Keine Serie")).not.toBeInTheDocument();
    expect(screen.queryByText("–")).not.toBeInTheDocument();
  });

  it("the excluded artists are not called unknown", async () => {
    vi.spyOn(api, "artists").mockImplementation(fail);
    wrap(<StatisticsTab />);
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(screen.queryByText("Unbekannter Artist")).not.toBeInTheDocument();
  });
});
