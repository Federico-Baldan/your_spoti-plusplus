import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { storyPeriod } from "@/lib/story";
import { Slide } from "./Slide";

const song = (n: number) => ({
  count: 10 - n,
  duration_ms: 60_000,
  track: {
    id: `t${n}`,
    name: `Song ${n}`,
    external_urls: { spotify: `https://open.spotify.com/track/t${n}` },
  },
  artist: { id: "a", name: "Artist" },
  album: { id: "al", name: "Album", images: [] },
});

function songs(onCreatePlaylist?: (ids: string[], name: string) => void) {
  return (
    <Slide
      id="songs"
      data={{ topSongs: [song(1), song(2), song(3)] } as never}
      period={storyPeriod(new Date(2026, 0, 1), new Date(2026, 11, 31))}
      periodName="2026"
      from="2026-01-01"
      byTime={false}
      slides={[]}
      onStart={() => {}}
      onAgain={() => {}}
      allStats={() => {}}
      onCreatePlaylist={onCreatePlaylist}
    />
  );
}

describe("the slide of the top songs", () => {
  it("offers the playlist to the owner, with the songs shown", () => {
    const create = vi.fn();
    render(songs(create));
    fireEvent.click(screen.getByRole("button"));
    expect(create).toHaveBeenCalledWith(
      ["t1", "t2", "t3"],
      expect.stringContaining("2026"),
    );
  });

  it("offers a guest no playlist", () => {
    render(songs());
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("Song 1")).toBeInTheDocument();
  });
});

// The period before is asked for after the period itself, so the slide of the
// hours is often shown before that answer is in (and without it when it fails).
describe("the slide of the hours", () => {
  const month = { _id: { year: 2026, month: 3 }, count: 7_200_000 };

  it.each([
    ["still loading", undefined],
    ["not to be had", null],
  ])("is shown while the period before is %s", (_, previous) => {
    render(
      <Slide
        id="hours"
        data={
          {
            time: [month],
            counts: [{ _id: month._id, count: 40 }],
            previous,
          } as never
        }
        period={storyPeriod(new Date(2026, 0, 1), new Date(2026, 11, 31))}
        periodName="2026"
        from="2026-01-01"
        byTime={false}
        slides={[]}
        onStart={() => {}}
        onAgain={() => {}}
        allStats={() => {}}
      />,
    );
    expect(screen.getByText(/40 Wiedergaben/)).toBeInTheDocument();
  });
});
