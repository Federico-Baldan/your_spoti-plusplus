import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type { CleanupAction } from "@/api/types";
import { actionErrorText } from "@/lib/action-errors";
import { RecentActions } from "./RecentActions";

const action: CleanupAction = {
  id: 1,
  createdAt: new Date().toISOString(),
  source: { id: "liked", name: "Liked Songs" } as CleanupAction["source"],
  archive: null,
  tracks: [
    {
      id: "a",
      uri: "spotify:track:a",
      name: "Song a",
      artists: [],
      album: { id: "al", name: "Album", image: null },
      duration_ms: 1,
    } as CleanupAction["tracks"][number],
  ],
  undoneAt: null,
  incomplete: true,
};

describe("RecentActions", () => {
  it("marks an action that stopped part way", async () => {
    vi.spyOn(api, "cleanupActions").mockResolvedValue([action]);
    render(
      <MemoryRouter>
        <QueryClientProvider client={new QueryClient()}>
          <RecentActions onUndo={async () => {}} />
        </QueryClientProvider>
      </MemoryRouter>,
    );
    expect(
      await screen.findByText(/Unterbrochen: „Rückgängig“ stellt wieder her/),
    ).toBeInTheDocument();
  });

  it("explains that an action is still running", () => {
    expect(
      actionErrorText(new ApiError(409, "ACTION_BUSY", "busy"), "Fehler."),
    ).toBe("Diese Aktion läuft noch. Versuche es gleich noch einmal.");
  });
});
