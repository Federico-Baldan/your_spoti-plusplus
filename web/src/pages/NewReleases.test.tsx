import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import type { NewReleasesResponse, Release } from "@/api/types";
import { releaseGroup } from "@/lib/releases";
import NewReleases from "./NewReleases";

vi.mock("@/context/app-context", () => ({
  useApp: () => ({ guest: false, user: { settings: {} } }),
}));
vi.mock("@/components/PageHeader", () => ({
  PageHeader: ({ title }: { title: string }) => <h1>{title}</h1>,
}));

const release = (r: Partial<Release> & { id: string }): Release => ({
  name: r.id,
  type: "album",
  artists: [{ id: "ar1", name: "Alpha" }],
  images: [],
  releaseDate: "2026-06-09",
  precision: "day",
  url: `https://open.spotify.com/album/${r.id}`,
  isNew: false,
  ...r,
});

const data: NewReleasesResponse = {
  releases: [
    release({ id: "Week", isNew: true }),
    release({ id: "Month", type: "single", releaseDate: "2026-06-02" }),
    release({ id: "Older", releaseDate: "2026-03", precision: "month" }),
  ],
  more: false,
  today: "2026-06-10",
  missingScope: false,
  followed: 3,
  checked: 3,
  syncedAt: "2026-06-10T08:00:00Z",
  seenAt: "2026-06-09T08:00:00Z",
  capped: false,
  refreshAt: null,
  off: "",
};

function mock(d: Partial<NewReleasesResponse> = {}) {
  return {
    list: vi.spyOn(api, "newReleases").mockResolvedValue({ ...data, ...d }),
    seen: vi.spyOn(api, "markReleasesSeen").mockResolvedValue(),
    refresh: vi
      .spyOn(api, "refreshReleases")
      .mockResolvedValue({ refreshAt: "2026-06-10T18:00:00Z" }),
    play: vi.spyOn(api, "play").mockResolvedValue(),
  };
}

const show = () =>
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>
        <NewReleases />
      </QueryClientProvider>
    </MemoryRouter>,
  );

describe("releaseGroup", () => {
  // 10 June 2026 is a Wednesday.
  it.each([
    ["2026-06-08", "day", "week"],
    ["2026-06-12", "day", "week"],
    ["2026-06-07", "day", "month"],
    ["2026-05-31", "day", "earlier"],
    ["2026-06", "month", "month"],
    ["2026-05", "month", "earlier"],
    ["2026", "year", "earlier"],
  ] as const)("%s (%s)", (date, precision, want) =>
    expect(releaseGroup(date, precision, "2026-06-10")).toBe(want),
  );
});

describe("NewReleases", () => {
  afterEach(() => vi.restoreAllMocks());

  it("groups by age, links to Spotify and marks the visit", async () => {
    const m = mock();
    show();
    const week = await screen.findByRole("region", { name: "Diese Woche" });
    expect(within(week).getByRole("link", { name: "Week" })).toHaveAttribute(
      "href",
      "https://open.spotify.com/album/Week",
    );
    expect(within(week).getByText("Neu")).toBeInTheDocument();
    expect(
      within(screen.getByRole("region", { name: "Diesen Monat" })).getByRole(
        "link",
        { name: "Month" },
      ),
    ).toBeInTheDocument();
    expect(
      within(screen.getByRole("region", { name: "Früher" })).getByRole("link", {
        name: "Older",
      }),
    ).toBeInTheDocument();
    await vi.waitFor(() => expect(m.seen).toHaveBeenCalledTimes(1));
    // marked as new until the page is left
    expect(screen.getByText("Neu")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Week abspielen" }));
    await vi.waitFor(() =>
      expect(m.play).toHaveBeenCalledWith("Week", "album"),
    );
  });

  it("filters by type and refreshes", async () => {
    const m = mock();
    show();
    await screen.findByRole("region", { name: "Diese Woche" });
    fireEvent.click(screen.getByRole("radio", { name: "Singles" }));
    await vi.waitFor(() =>
      expect(m.list).toHaveBeenLastCalledWith(
        "single",
        50,
        0,
        "2026-06-09T08:00:00Z",
      ),
    );
    fireEvent.click(screen.getByRole("button", { name: "Jetzt prüfen" }));
    await vi.waitFor(() => expect(m.refresh).toHaveBeenCalled());
  });

  it("keeps the new markers for the whole visit", async () => {
    // Like the server: "new" is measured against `since`, else against the
    // last visit, which marking the visit moves to now.
    let seenAt = "2026-06-09T08:00:00Z";
    const found = "2026-06-10T07:00:00Z";
    const m = mock();
    m.seen.mockImplementation(async () => {
      seenAt = "2026-06-10T09:00:00Z";
    });
    m.list.mockImplementation(async (_kind, _nb, offset, since) => ({
      ...data,
      seenAt,
      more: offset === 0,
      releases: [
        release({
          id: offset === 0 ? "Week" : "Second",
          isNew: found > (since ?? seenAt),
        }),
      ],
    }));
    show();
    expect(await screen.findByText("Neu")).toBeInTheDocument();
    await vi.waitFor(() => expect(m.seen).toHaveBeenCalledTimes(1));

    fireEvent.click(screen.getByRole("radio", { name: "Alben" }));
    await vi.waitFor(() => expect(m.list).toHaveBeenCalledTimes(2));
    fireEvent.click(await screen.findByRole("button", { name: "Mehr laden" }));
    await screen.findByRole("link", { name: "Second" });
    expect(screen.getAllByText("Neu")).toHaveLength(2);
    fireEvent.click(screen.getByRole("button", { name: "Jetzt prüfen" }));
    await vi.waitFor(() =>
      expect(m.list.mock.calls.length).toBeGreaterThanOrEqual(5),
    );
    expect(screen.getAllByText("Neu")).toHaveLength(2);
    expect(m.seen).toHaveBeenCalledTimes(1);
  });

  it("asks to reconnect without the permission", async () => {
    const m = mock({
      missingScope: true,
      releases: [],
      followed: 0,
      checked: 0,
      syncedAt: null,
    });
    show();
    expect(
      await screen.findByRole("button", { name: "Spotify neu verbinden" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent("user-follow-read");
    expect(
      screen.queryByRole("button", { name: "Jetzt prüfen" }),
    ).not.toBeInTheDocument();
    expect(m.seen).not.toHaveBeenCalled();
  });

  it("shows how far the first reading is", async () => {
    mock({ releases: [], checked: 1 });
    show();
    expect(
      await screen.findByText(/1 von 3 gefolgten Künstlern/),
    ).toBeInTheDocument();
  });

  it("says when looking up is switched off, without offering a refresh", async () => {
    mock({ off: "account" });
    show();
    expect(
      await screen.findByText(/für dein Konto ausgeschaltet/),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Einstellungen" })).toHaveAttribute(
      "href",
      "/settings/statistics",
    );
    expect(screen.queryByRole("button", { name: "Jetzt prüfen" })).toBeNull();
    // what was found before stays listed
    expect(screen.getByRole("link", { name: "Week" })).toBeInTheDocument();
  });

  it("says when the server has it off", async () => {
    mock({ off: "server" });
    show();
    expect(
      await screen.findByText(/auf diesem Server ausgeschaltet/),
    ).toBeInTheDocument();
  });
});
