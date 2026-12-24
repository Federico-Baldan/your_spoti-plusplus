import type { RankResponse } from "@/api/types";
import { formatNumber } from "@/lib/format";

/**
 * Rank of the k-th row of a neighbourhood. The rows start one above the item
 * (index counts from 0), or at the top.
 */
export function positionOf(rank: RankResponse, k: number) {
  return Math.max(rank.index - 1, 0) + k + 1;
}

/** "#12": the all-time rank of one id, if the response holds it. */
export function rankLabel(rank: RankResponse | undefined, id: string) {
  const k = rank?.results.findIndex((r) => r.id === id) ?? -1;
  return rank && k >= 0 ? `#${formatNumber(positionOf(rank, k))}` : "–";
}
