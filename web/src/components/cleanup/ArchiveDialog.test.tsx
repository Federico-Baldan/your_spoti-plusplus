import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import type { Playlist, PlaylistRef } from "@/api/types";
import { ArchiveDialog } from "./ArchiveDialog";

afterEach(() => {
  vi.restoreAllMocks();
  localStorage.clear();
});

describe("the remembered archive playlist", () => {
  const playlist = (id: string) =>
    ({ id, name: id, images: [] }) as unknown as Playlist;

  function open(list: Promise<Playlist[]>) {
    localStorage.setItem(
      "ys-cleanup-archive",
      JSON.stringify({ liked: { playlistId: "gone" } }),
    );
    vi.spyOn(api, "playlists").mockReturnValue(list);
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ArchiveDialog
          source={{ id: "liked", name: "Mix" } as PlaylistRef}
          count={1}
          onClose={() => {}}
          onMove={() => Promise.resolve()}
          onRemoveOnly={() => {}}
        />
      </QueryClientProvider>,
    );
    return () => screen.getByRole("button", { name: "Verschieben" });
  }

  it("cannot be used before the playlists are there", () => {
    const submit = open(new Promise(() => {}));
    expect(submit()).toBeDisabled();
  });

  it("cannot be used when it is no longer in the library", async () => {
    const submit = open(Promise.resolve([playlist("other")]));
    await screen.findByRole("combobox");
    expect(submit()).toBeDisabled();
  });

  it("is offered again while it is there", async () => {
    const submit = open(Promise.resolve([playlist("gone")]));
    await screen.findByRole("combobox");
    expect(submit()).toBeEnabled();
  });
});
