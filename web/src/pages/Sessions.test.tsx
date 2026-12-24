import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import type { Session } from "@/api/types";
import { formatSpan } from "@/lib/format";
import Sessions from "./Sessions";

const interval = {
  start: new Date("2026-01-01T00:00:00Z"),
  end: new Date("2026-04-01T00:00:00Z"),
  timesplit: "month",
};
const user = { settings: {} };
vi.mock("@/context/app-context", () => ({
  useApp: () => ({ interval, user, guest: true }),
  useUser: () => user,
}));
vi.mock("@/components/PageHeader", () => ({
  PageHeader: ({ title }: { title: string }) => <h1>{title}</h1>,
}));
vi.mock("@/components/Cover", () => ({
  PlayButton: () => null,
  SpotifyCover: () => null,
}));
vi.mock("@/components/TrackSelection", () => ({ TrackOptions: () => null }));

afterEach(() => vi.restoreAllMocks());

const play = (i: number) => ({
  subtract: 0,
  info: {
    _id: `p${i}`,
    id: "t1",
    albumId: "al1",
    primaryArtistId: "ar1",
    artistIds: ["ar1"],
    durationMs: 200000,
    played_at: new Date(Date.UTC(2026, 2, 1, 10, i * 4)).toISOString(),
  },
});

const session = (over: Partial<Session>): Session => ({
  sessionLength: 240000,
  playCount: 2,
  end: "2026-03-01T10:07:20.000Z",
  distanceToLast: { distance: [play(0), play(1)] as never },
  full_tracks: {},
  ...over,
});

const show = async (s: Session) => {
  vi.spyOn(api, "sessions").mockResolvedValue([s]);
  vi.spyOn(api, "albums").mockResolvedValue([]);
  vi.spyOn(api, "artists").mockResolvedValue([]);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <Sessions />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  const trigger = await screen.findByRole("button");
  fireEvent.click(trigger);
  return trigger;
};

describe("longest sessions", () => {
  // The server lists only the first plays of a very long session.
  it("shows the size and span of the whole session, and says what is left out", async () => {
    const trigger = await show(
      session({ playCount: 2500, end: "2026-03-05T10:00:00.000Z" }),
    );
    expect(trigger).toHaveTextContent("2500 Songs");
    expect(trigger).toHaveTextContent(
      formatSpan(
        new Date("2026-03-01T10:00:00Z"),
        new Date("2026-03-05T10:00:00Z"),
      ),
    );
    expect(
      screen.getByText("Die ersten 2 von 2500 Songs werden angezeigt."),
    ).toBeInTheDocument();
  });

  it("says nothing about a session that is listed whole", async () => {
    const trigger = await show(session({}));
    expect(trigger).toHaveTextContent("2 Songs");
    expect(screen.queryByText(/werden angezeigt/)).not.toBeInTheDocument();
  });
});
