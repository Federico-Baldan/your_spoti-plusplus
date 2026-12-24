/** A column narrower than this cannot carry an outline and still read. */
const MIN_WIDTH = 6;

export type CompareLayout =
  { mode: "pair"; width: number; gap: number } | { mode: "mark" };

/**
 * How a bucket `step` pixels wide shows the period before: as a column of its
 * own beside this one, or, where two do not fit, as a mark at its height.
 */
export function compareLayout(step: number): CompareLayout {
  const gap = step >= 60 ? 3 : 2;
  // The rest of the slot keeps one pair apart from the next.
  const width = Math.min(28, Math.floor((step * 0.78 - gap) / 2));
  return width >= MIN_WIDTH ? { mode: "pair", width, gap } : { mode: "mark" };
}
