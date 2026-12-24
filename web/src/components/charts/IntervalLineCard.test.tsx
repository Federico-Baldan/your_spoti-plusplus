import { useEffect } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { IntervalLineCard } from "./IntervalLineCard";

const interval = {
  start: new Date("2026-03-01T00:00:00Z"),
  end: new Date("2026-03-08T00:00:00Z"),
  timesplit: "day",
};
vi.mock("@/context/app-context", () => ({
  useApp: () => ({
    interval,
    intervalDetail: { type: "predefined", name: "week" },
    user: { settings: {} },
  }),
}));
const chart = vi.hoisted(() => ({ marked: false }));
vi.mock("./TimeSeriesChart", () => ({
  TimeSeriesChart: function Chart({
    onMarked,
  }: {
    onMarked?: (marked: boolean) => void;
  }) {
    useEffect(() => onMarked?.(chart.marked), [onMarked]);
    return null;
  },
}));

const show = (compare?: boolean) => {
  const fetch = vi.fn(async () => [
    // one bucket of the period before, one of this one, in the server's order
    { _id: { year: 2026, month: 2, day: 23 }, count: 2 },
    { _id: { year: 2026, month: 3, day: 2 }, count: 1 },
  ]);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <IntervalLineCard
        title="t"
        queryKey="songs-per"
        fetch={fetch}
        value={(r) => r.count}
        valueFormat={String}
        valueLabel="v"
        compare={compare}
      />
    </QueryClientProvider>,
  );
  return fetch;
};

describe("IntervalLineCard", () => {
  it("asks for the period before only when it compares", async () => {
    const plain = show();
    const comparing = show(true);
    await waitFor(() => expect(comparing).toHaveBeenCalledTimes(2));
    expect(plain).toHaveBeenCalledTimes(1);
  });

  it.each([
    [false, ".key-ghost"],
    [true, ".key-mark"],
  ])("legend of the period before, marked %s", async (marked, key) => {
    chart.marked = marked;
    show(true);
    await waitFor(() => expect(document.querySelector(key)).not.toBeNull());
    expect(document.querySelectorAll(".key-ghost, .key-mark")).toHaveLength(1);
  });
});
