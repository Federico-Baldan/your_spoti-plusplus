import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import { TopListShell } from "@/components/tops/TopListShell";
import { useInfiniteList } from "@/hooks/use-infinite-list";
import NewReleases from "./NewReleases";
import Podcasts from "./Podcasts";
import Skips from "./Skips";
import TopGenres from "./TopGenres";

const interval = {
  start: new Date("2026-01-01T00:00:00Z"),
  end: new Date("2026-02-01T00:00:00Z"),
  timesplit: "day",
};
vi.mock("@/context/app-context", () => ({
  useApp: () => ({ interval, user: { settings: {} }, guest: false }),
}));
vi.mock("@/components/PageHeader", () => ({
  PageHeader: ({ title }: { title: string }) => <h1>{title}</h1>,
}));
vi.mock("@/components/charts/GenreTimelineChart", () => ({
  GenreTimelineChart: () => null,
}));
vi.mock("@/components/charts/IntervalLineCard", () => ({
  IntervalLineCard: () => null,
}));

// Like a list end that stays on screen: a new observer reports it at once.
beforeEach(() => {
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      callback: IntersectionObserverCallback;
      constructor(callback: IntersectionObserverCallback) {
        this.callback = callback;
      }
      observe() {
        setTimeout(() =>
          this.callback(
            [{ isIntersecting: true } as IntersectionObserverEntry],
            this as unknown as IntersectionObserver,
          ),
        );
      }
      disconnect() {}
    },
  );
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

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

const fail = () => Promise.reject(new ApiError(500, "BOOM", "boom"));
const pause = () => new Promise((r) => setTimeout(r, 200));

function RankedList({ page }: { page: (offset: number) => Promise<number[]> }) {
  const list = useInfiniteList(["t"], page);
  return (
    <TopListShell
      isLoading={list.isLoading}
      error={list.error}
      retry={() => void list.refetch()}
      isEmpty={list.items.length === 0}
      emptyTitle="leer"
      hasMore={list.hasMore}
      isFetchingMore={list.isFetchingMore}
      moreError={list.moreError}
      loadMore={list.loadMore}
    >
      <p>{list.items.length} Zeilen</p>
    </TopListShell>
  );
}

describe("a next page that fails", () => {
  it("is not asked again by itself, and can be retried", async () => {
    const page = vi.fn((offset: number) =>
      offset === 0 ? Promise.resolve([...Array(20).keys()]) : fail(),
    );
    wrap(<RankedList page={page} />);
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    await pause();
    expect(page).toHaveBeenCalledTimes(2);
    fireEvent.click(screen.getByRole("button", { name: "Erneut versuchen" }));
    await vi.waitFor(() => expect(page).toHaveBeenCalledTimes(3));
    await pause();
    expect(page).toHaveBeenCalledTimes(3);
    expect(screen.getByText("20 Zeilen")).toBeInTheDocument();
  });

  const more = async () => {
    fireEvent.click(await screen.findByRole("button", { name: "Mehr laden" }));
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  };

  it("is reported on Top genres", async () => {
    vi.spyOn(api, "topGenres").mockImplementation((_s, _e, _n, offset) =>
      offset
        ? fail()
        : Promise.resolve({
            genres: [
              { genre: "art rock", count: 6, duration_ms: 1, artists: [] },
            ],
            genreCount: 40,
            total: { count: 8, duration_ms: 2 },
            covered: { count: 6, duration_ms: 1 },
            musicbrainz: false,
            pending: 0,
          }),
    );
    wrap(<TopGenres />);
    await more();
  });

  it("is reported on Podcasts", async () => {
    vi.spyOn(api, "podcastSummary").mockResolvedValue({
      ms: 3_600_000,
      episodes: 40,
      shows: 1,
      musicMs: 0,
      ever: true,
      importedUntil: null,
    });
    vi.spyOn(api, "podcastShows").mockImplementation(
      (_s, _e, _k, _n, offset) =>
        offset
          ? fail()
          : Promise.resolve(
              Array.from({ length: 20 }, (_, i) => ({
                name: `Show ${i}`,
                kind: "episode" as const,
                episodes: 1,
                ms: 1000,
                lastPlayedAt: "2026-01-02T10:00:00Z",
              })),
            ),
    );
    vi.spyOn(api, "podcastEpisodes").mockResolvedValue([]);
    wrap(<Podcasts />);
    await more();
  });

  it("is reported on New releases", async () => {
    vi.spyOn(api, "markReleasesSeen").mockResolvedValue();
    vi.spyOn(api, "newReleases").mockImplementation((_k, _n, offset) =>
      offset
        ? fail()
        : Promise.resolve({
            releases: [],
            more: true,
            today: "2026-06-10",
            missingScope: false,
            followed: 3,
            checked: 3,
            syncedAt: "2026-06-10T08:00:00Z",
            seenAt: null,
            capped: false,
            refreshAt: null,
            off: "",
          }),
    );
    wrap(<NewReleases />);
    await more();
  });

  it("is reported on Skips", async () => {
    vi.spyOn(api, "skips").mockImplementation((_s, _e, _n, offset) =>
      offset
        ? fail()
        : Promise.resolve({
            trackedSince: "2025-01-01T00:00:00Z",
            totals: { events: 100, skips: 50 },
            songs: Array.from({ length: 100 }, () => ({
              track: null,
              album: null,
              artist: null,
              plays: 2,
              skips: 1,
              skipRate: 0.5,
              avgListenedMs: 1,
              avgListenedRatio: 0.5,
              lastSkippedAt: null,
            })),
            estimated: [],
          }),
    );
    wrap(<Skips />);
    fireEvent.click(
      (await screen.findAllByRole("button", { name: "Mehr laden" }))[0]!,
    );
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });
});
