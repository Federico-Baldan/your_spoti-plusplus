import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type { CleanupTrack, CleanupTracksResponse } from "@/api/types";
import Cleanup from "./Cleanup";

vi.mock("@/context/app-context", () => ({
  useApp: () => ({ guest: false, user: { settings: {} } }),
}));
vi.mock("@/hooks/use-play", () => ({ usePlay: () => vi.fn() }));
vi.mock("@/components/PageHeader", () => ({
  PageHeader: () => null,
}));

const track = (position: number, id: string, duplicateOf: number | null) =>
  ({
    position,
    addedAt: "2020-01-01T00:00:00Z",
    track: {
      id,
      uri: `spotify:track:${id}`,
      name: `Song ${id}${position}`,
      artists: [],
      album: { id: "al", name: "Album", image: null },
      duration_ms: 1000,
    },
    plays: 0,
    playsSinceAdded: 0,
    lastPlayedAt: null,
    skips: 0,
    skipEvents: 0,
    contextSkips: 0,
    contextEvents: 0,
    duplicateOf,
    sourcePlays: 0,
    otherPlays: 0,
    otherEvents: 0,
    otherSkips: 0,
    historyEvents: 0,
    historySkips: 0,
    likedElsewhere: false,
    playable: true,
  }) as CleanupTrack;

const data: CleanupTracksResponse = {
  source: { id: "liked", name: "Mix", isLiked: false, trackCount: 3 },
  tracks: [track(0, "a", null), track(1, "b", null), track(2, "a", 0)],
  skipTrackerSince: null,
  contextSince: null,
  country: null,
} as CleanupTracksResponse;

function show() {
  const client = new QueryClient();
  vi.spyOn(api, "cleanupSources").mockResolvedValue([]);
  vi.spyOn(api, "cleanupActions").mockResolvedValue([]);
  vi.spyOn(api, "cleanupTracks").mockResolvedValue(data);
  const apply = vi.spyOn(api, "cleanupApply").mockResolvedValue({
    actionId: 1,
    archived: 0,
    removed: 1,
    archive: null,
  });
  render(
    <MemoryRouter>
      <QueryClientProvider client={client}>
        <Cleanup />
      </QueryClientProvider>
    </MemoryRouter>,
  );
  // what a late reload from Spotify does
  const reload = () =>
    act(async () => {
      client.setQueryData(
        ["cleanup-tracks", "liked"],
        { ...data, tracks: [...data.tracks] },
        { updatedAt: Date.now() + 5000 },
      );
      await new Promise((r) => setTimeout(r, 20));
    });
  return { apply, reload };
}

const check = async (name: string) =>
  fireEvent.click(
    await screen.findByRole("checkbox", { name: `${name} auswählen` }),
  );

const openRemove = () =>
  fireEvent.click(screen.getByRole("button", { name: "Nur entfernen …" }));

const confirm = () =>
  act(async () => {
    fireEvent.click(
      screen.getByRole("button", { name: "Endgültig entfernen" }),
    );
  });

describe("Cleanup removal", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it("sends only the selected copy and says that the other one stays", async () => {
    const m = show();
    await check("Song a2");
    openRemove();
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("1 Song ohne Ablage entfernen?");
    expect(dialog).toHaveTextContent(/nicht ausgewählt.*Hinzugefügt am/);
    await confirm();
    expect(m.apply).toHaveBeenCalledWith(
      "liked",
      [{ id: "a", position: 2, copies: 2 }],
      null,
    );
  });

  it("says nothing about copies when every copy is selected", async () => {
    show();
    await check("Song a0");
    await check("Song a2");
    openRemove();
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("2 Songs ohne Ablage entfernen?");
    expect(dialog).not.toHaveTextContent("Hinzugefügt am");
  });

  it("keeps the confirmed rows when a reload lands under the dialog", async () => {
    const m = show();
    await check("Song b1");
    openRemove();
    await m.reload();
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("1 Song ohne Ablage entfernen?");
    await confirm();
    expect(m.apply).toHaveBeenCalledWith(
      "liked",
      [{ id: "b", position: 1, copies: 1 }],
      null,
    );
  });

  it("keeps the selection over a reload", async () => {
    const m = show();
    await check("Song b1");
    await m.reload();
    expect(
      within(screen.getByRole("status")).getByText("1 Song ausgewählt"),
    ).toBeInTheDocument();
  });
});

describe("a refused list", () => {
  it("is not asked again at once: that would cost the request twice", async () => {
    vi.spyOn(api, "cleanupSources").mockResolvedValue([
      { id: "liked", name: "Mix", isLiked: true, trackCount: 3 },
    ] as never);
    vi.spyOn(api, "cleanupActions").mockResolvedValue([]);
    const load = vi
      .spyOn(api, "cleanupTracks")
      .mockRejectedValue(new ApiError(429, "SPOTIFY_LIMIT", "x", 60));
    render(
      <MemoryRouter initialEntries={["/cleanup?source=liked"]}>
        <QueryClientProvider
          client={
            new QueryClient({
              defaultOptions: { queries: { retryDelay: 0, retry: false } },
            })
          }
        >
          <Cleanup />
        </QueryClientProvider>
      </MemoryRouter>,
    );
    await vi.waitFor(() => expect(load).toHaveBeenCalled());
    await act(() => new Promise((r) => setTimeout(r, 1500)));
    expect(load).toHaveBeenCalledTimes(1);
  });
});
