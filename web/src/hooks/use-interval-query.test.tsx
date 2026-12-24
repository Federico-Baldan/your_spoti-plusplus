import type { ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { Interval } from "@/lib/intervals";
import { useIntervalQuery } from "./use-interval-query";

const today: Interval = {
  start: new Date("2026-03-08T00:00:00Z"),
  end: new Date("2026-03-08T11:00:00Z"),
  timesplit: "hour",
} as Interval;
const year: Interval = {
  start: new Date("2025-03-08T00:00:00Z"),
  end: new Date("2026-03-08T11:00:00Z"),
  timesplit: "month",
} as Interval;

const app = vi.hoisted(() => ({ interval: {} as Interval }));
vi.mock("@/context/app-context", () => ({
  useApp: () => ({ interval: app.interval, user: { settings: {} } }),
}));

describe("useIntervalQuery", () => {
  // The rows on screen while another period loads are still those of the old
  // one. Bucketed over the new range, a day of hours became a year of hours
  // and froze the page.
  it("keeps the interval of the rows it still shows", async () => {
    app.interval = today;
    const client = new QueryClient();
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    let answer: (rows: string) => void = () => {};
    const fetch = (i: Interval) =>
      i.timesplit === "hour"
        ? Promise.resolve("hours")
        : new Promise<string>((r) => (answer = r));
    const hook = renderHook(() => useIntervalQuery(["k"], fetch), { wrapper });
    await waitFor(() => expect(hook.result.current.data).toBe("hours"));

    app.interval = year;
    hook.rerender();
    expect(hook.result.current.stale).toBe(true);
    expect(hook.result.current.data).toBe("hours");
    expect(hook.result.current.interval).toEqual(today);

    answer("months");
    await waitFor(() => expect(hook.result.current.data).toBe("months"));
    expect(hook.result.current.stale).toBe(false);
    expect(hook.result.current.interval).toEqual(year);
  });
});
