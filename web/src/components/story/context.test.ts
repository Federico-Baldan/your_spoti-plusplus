import { describe, expect, it } from "vitest";
import { FIELDS } from "./context";

// The order of the slides (lib/story): most of them can be left out.
const ORDER = [
  "opening",
  "hours",
  "day",
  "streak",
  "hour",
  "artist",
  "artists",
  "song",
  "songs",
  "album",
  "session",
  "first",
  "year",
  "genres",
  "podcasts",
  "summary",
] as const;

describe("story grounds", () => {
  // Also with two slides in a row left out, neighbours must not look alike.
  it("differ for slides up to three places apart", () => {
    const alike = ORDER.flatMap((id, i) =>
      ORDER.slice(i + 1, i + 4)
        .filter((other) => FIELDS[other].ground === FIELDS[id].ground)
        .map((other) => `${id}/${other}`),
    );
    expect(alike).toEqual([]);
  });

  it("use dark ink on the pale grounds only", () => {
    const pale = ["sand", "aqua", "mist"];
    for (const id of ORDER)
      expect([id, FIELDS[id].tone]).toEqual([
        id,
        pale.includes(FIELDS[id].ground) ? "dark" : "light",
      ]);
  });
});
