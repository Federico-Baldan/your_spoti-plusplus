import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import type { SpokenSummary } from "@/api/types";
import Podcasts from "./Podcasts";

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
vi.mock("@/components/charts/IntervalLineCard", () => ({
  IntervalLineCard: ({ title }: { title: string }) => <h2>{title}</h2>,
}));

const summary: SpokenSummary = {
  ms: 3_600_000,
  episodes: 4,
  shows: 2,
  musicMs: 10_800_000,
  ever: true,
  importedUntil: null,
};

function mock(s: Partial<SpokenSummary> = {}) {
  vi.spyOn(api, "podcastSummary").mockResolvedValue({ ...summary, ...s });
  const shows = vi.spyOn(api, "podcastShows").mockResolvedValue([
    {
      name: "Show A",
      kind: "episode",
      episodes: 2,
      ms: 960_000,
      lastPlayedAt: "2026-01-02T10:00:00Z",
    },
    {
      name: "",
      kind: "episode",
      episodes: 1,
      ms: 60_000,
      lastPlayedAt: "2026-01-02T10:00:00Z",
    },
  ]);
  const episodes = vi.spyOn(api, "podcastEpisodes").mockResolvedValue([
    {
      name: "Episode One",
      show: "Show A",
      kind: "episode",
      ms: 900_000,
      lastPlayedAt: "2026-01-02T10:00:00Z",
      url: "https://open.spotify.com/episode/abc",
    },
  ]);
  return { shows, episodes };
}

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Podcasts />
    </QueryClientProvider>,
  );

describe("Podcasts", () => {
  afterEach(() => vi.restoreAllMocks());

  it("shows time, shows and episodes with links to Spotify", async () => {
    mock();
    show();
    expect(
      await screen.findByRole("link", { name: "Episode One" }),
    ).toHaveAttribute("href", "https://open.spotify.com/episode/abc");
    expect(screen.getByText("Unbekannte Sendung")).toBeInTheDocument();
    // 1 h spoken of 4 h listening
    expect(screen.getByText("25 %")).toBeInTheDocument();
  });

  it("filters the episodes of one show, also the unnamed one", async () => {
    const { episodes } = mock();
    show();
    fireEvent.click(await screen.findByRole("button", { name: "Show A" }));
    expect(await screen.findByText("Folgen von Show A")).toBeInTheDocument();
    expect(episodes).toHaveBeenLastCalledWith(
      interval.start,
      interval.end,
      "",
      20,
      0,
      "Show A",
    );
    fireEvent.click(screen.getByRole("button", { name: "Unbekannte Sendung" }));
    await vi.waitFor(() =>
      expect(episodes).toHaveBeenLastCalledWith(
        interval.start,
        interval.end,
        "",
        20,
        0,
        "",
      ),
    );
    fireEvent.click(screen.getByRole("button", { name: "Alle anzeigen" }));
    expect(await screen.findByText("Top-Folgen")).toBeInTheDocument();
  });

  it("asks for one kind", async () => {
    const { shows } = mock();
    show();
    fireEvent.click(screen.getByRole("radio", { name: "Hörbücher" }));
    await vi.waitFor(() =>
      expect(shows).toHaveBeenLastCalledWith(
        interval.start,
        interval.end,
        "audiobook",
        20,
        0,
      ),
    );
  });

  it("explains how to get data when there is none at all", async () => {
    mock({ ever: false, ms: 0, episodes: 0, shows: 0 });
    show();
    expect(
      await screen.findByText(/erweiterten Streamingverlauf/),
    ).toBeInTheDocument();
    expect(screen.queryByText("Top-Folgen")).not.toBeInTheDocument();
  });
});
