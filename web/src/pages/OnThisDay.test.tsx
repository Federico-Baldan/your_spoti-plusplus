import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import type { OnThisDayResponse } from "@/api/types";
import { OnThisDayCard } from "@/components/home/OnThisDayCard";
import { DateFormatter } from "@/lib/date";
import { shiftDay } from "@/lib/on-this-day";
import OnThisDay from "./OnThisDay";

const openPlaylist = vi.fn();
vi.mock("@/context/app-context", () => ({
  useApp: () => ({ guest: false, user: { settings: {} } }),
}));
vi.mock("@/context/playlist-context", () => ({
  usePlaylist: () => ({ openPlaylist }),
}));
vi.mock("@/components/PageHeader", () => ({
  PageHeader: ({ title }: { title: string }) => <h1>{title}</h1>,
}));

const data: OnThisDayResponse = {
  date: "05-10",
  timezone: "Europe/Paris",
  since: "2023-05-10",
  hasFullYear: true,
  years: [
    {
      year: 2025,
      yearsAgo: 1,
      date: "2025-05-10",
      plays: 2,
      durationMs: 260000,
      tracks: [
        {
          id: "t1",
          name: "Song One",
          artists: [{ id: "ar1", name: "Alpha" }],
          album: { id: "al1", name: "First" },
          count: 2,
        },
      ],
      artists: [{ id: "ar1", name: "Alpha", count: 2 }],
      newArtists: [{ id: "ar3", name: "Gamma", count: 1 }],
      trackIds: ["t1", "t4"],
    },
    {
      year: 2023,
      yearsAgo: 3,
      date: "2023-05-10",
      plays: 1,
      durationMs: 1000,
      tracks: [],
      artists: [],
      newArtists: [],
      trackIds: [],
    },
  ],
};

const show = (node: React.ReactNode, url = "/on-this-day") =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <QueryClientProvider client={new QueryClient()}>
        {node}
      </QueryClientProvider>
    </MemoryRouter>,
  );

describe("shiftDay", () => {
  it.each([
    ["05-10", 1, "05-11"],
    ["12-31", 1, "01-01"],
    ["01-01", -1, "12-31"],
    ["02-28", 1, "02-29"],
    ["03-01", -1, "02-29"],
  ])("%s %d", (date, by, want) => expect(shiftDay(date, by)).toBe(want));
});

describe("OnThisDay", () => {
  afterEach(() => vi.restoreAllMocks());

  it("lists the earlier years and saves a day as a playlist", async () => {
    vi.spyOn(api, "onThisDay").mockResolvedValue(data);
    show(<OnThisDay />);
    expect(await screen.findByText(/Vor 1 Jahr/)).toBeInTheDocument();
    expect(screen.getByText(/Vor 3 Jahren/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Song One" })).toHaveAttribute(
      "href",
      "/song/t1",
    );
    expect(screen.getByRole("link", { name: "Gamma" })).toBeInTheDocument();
    fireEvent.click(
      screen.getByRole("button", { name: "Tag als Playlist speichern" }),
    );
    expect(openPlaylist).toHaveBeenCalledWith(
      { type: "specific", songIds: ["t1", "t4"] },
      expect.anything(),
    );
  });

  it("asks for the day in the address and steps through days", async () => {
    const get = vi.spyOn(api, "onThisDay").mockResolvedValue(data);
    show(<OnThisDay />, "/on-this-day?date=05-10");
    await screen.findByText(/Vor 3 Jahren/);
    expect(get).toHaveBeenLastCalledWith("05-10");
    fireEvent.click(screen.getByRole("button", { name: "Nächster Tag" }));
    await vi.waitFor(() => expect(get).toHaveBeenLastCalledWith("05-11"));
  });

  it("says since when data exists while the history is short", async () => {
    vi.spyOn(api, "onThisDay").mockResolvedValue({
      ...data,
      since: "2026-03-01",
      hasFullYear: false,
      years: [],
    });
    show(<OnThisDay />);
    // the date follows the date format setting, not the UI language
    const since = DateFormatter.dayMonthYear(new Date(2026, 2, 1));
    expect(
      await screen.findByText(`Dein Verlauf beginnt am ${since}`, {
        exact: false,
      }),
    ).toBeInTheDocument();
  });
});

describe("OnThisDayCard", () => {
  afterEach(() => vi.restoreAllMocks());

  it("links to the page with the latest year", async () => {
    vi.spyOn(api, "onThisDay").mockResolvedValue(data);
    show(<OnThisDayCard />);
    expect(
      await screen.findByRole("link", { name: "Alle Jahre ansehen" }),
    ).toHaveAttribute("href", "/on-this-day");
    expect(screen.getByRole("link", { name: "Song One" })).toBeInTheDocument();
  });

  it("stays hidden with less than a year of history", async () => {
    const get = vi
      .spyOn(api, "onThisDay")
      .mockResolvedValue({ ...data, hasFullYear: false });
    const { container } = show(<OnThisDayCard />);
    await vi.waitFor(() => expect(get).toHaveBeenCalled());
    await new Promise((r) => setTimeout(r, 0));
    expect(container).toBeEmptyDOMElement();
  });
});
