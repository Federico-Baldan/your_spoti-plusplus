import { describe, expect, it } from "vitest";
import { positionOf, rankLabel } from "./rank";

/** The answer of /api/…/rank for the item at `index` of `size` (stats.Rank). */
function answer(size: number, index: number) {
  const from = Math.max(index - 1, 0);
  return {
    index,
    isMax: index === 0,
    isMin: index === size - 1,
    results: Array.from({ length: size }, (_, i) => ({
      id: `id${i}`,
      count: size - i,
    })).slice(from, from + 3),
  };
}

describe("positionOf", () => {
  it.each([
    [1, 0],
    [2, 0],
    [2, 1],
    [10, 0],
    [10, 5],
    [10, 8],
    [10, 9],
  ])("numbers the rows of %i items around item %i", (size, index) => {
    const rank = answer(size, index);
    expect(rank.results.map((_, k) => `id${positionOf(rank, k) - 1}`)).toEqual(
      rank.results.map((r) => r.id),
    );
    expect(rankLabel(rank, `id${index}`)).toBe(`#${index + 1}`);
  });
});
