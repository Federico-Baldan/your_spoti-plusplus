import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import type { TopGenresResponse } from "@/api/types";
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
  GenreTimelineChart: () => <div>timeline</div>,
}));

const data: TopGenresResponse = {
  genres: [
    {
      genre: "art rock",
      count: 6,
      duration_ms: 1_800_000,
      artists: [{ id: "a1", name: "Alpha", count: 6, duration_ms: 1_800_000 }],
    },
  ],
  genreCount: 1,
  total: { count: 8, duration_ms: 2_400_000 },
  covered: { count: 6, duration_ms: 1_800_000 },
  musicbrainz: false,
  pending: 0,
};

const show = (d: Partial<TopGenresResponse> = {}) => {
  vi.spyOn(api, "topGenres").mockResolvedValue({ ...data, ...d });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <TopGenres />
      </MemoryRouter>
    </QueryClientProvider>,
  );
};

describe("TopGenres", () => {
  afterEach(() => vi.restoreAllMocks());

  it("ranks genres with their share and links the artists", async () => {
    show();
    expect(await screen.findByText("art rock")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Alpha" })).toHaveAttribute(
      "href",
      "/artist/a1",
    );
    // 6 of 8 plays
    expect(screen.getAllByText(/75 %/).length).toBeGreaterThan(0);
    expect(
      screen.getByText(/75 % der Wiedergaben haben ein Genre/),
    ).toBeInTheDocument();
    expect(screen.queryByText(/MusicBrainz/)).not.toBeInTheDocument();
  });

  it("credits MusicBrainz and says how many artists are still waiting", async () => {
    show({ musicbrainz: true, pending: 3 });
    expect(
      await screen.findByRole("link", { name: "MusicBrainz" }),
    ).toHaveAttribute("href", "https://musicbrainz.org/");
    expect(screen.getByText(/3 Künstler werden noch/)).toBeInTheDocument();
  });

  it("lists the artists of a genre", async () => {
    const artists = vi
      .spyOn(api, "genreArtists")
      .mockResolvedValue([
        { id: "a2", name: "Beta", count: 2, duration_ms: 600_000 },
      ]);
    show();
    fireEvent.click(await screen.findByRole("button", { name: "art rock" }));
    expect(
      await screen.findByRole("link", { name: "Beta" }),
    ).toBeInTheDocument();
    expect(artists).toHaveBeenCalledWith(
      "art rock",
      interval.start,
      interval.end,
    );
  });

  it("explains the setting when no play has a genre", async () => {
    show({
      genres: [],
      genreCount: 0,
      covered: { count: 0, duration_ms: 0 },
    });
    expect(await screen.findByText(/GENRE_LOOKUP/)).toBeInTheDocument();
  });
});
