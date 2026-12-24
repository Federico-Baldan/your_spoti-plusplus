import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import { AppProvider, useApp } from "./app-context";

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function Period() {
  const { interval } = useApp();
  return (
    <p>
      {interval.start.getDate()}-{interval.end.getDate()}
    </p>
  );
}

describe("a tab left open past midnight", () => {
  it("moves Today to the new day", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date(2026, 11, 24, 23, 58));
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener: () => {},
      removeEventListener: () => {},
    }));
    vi.spyOn(api, "me").mockResolvedValue({ status: false });
    vi.spyOn(api, "globalPreferences").mockResolvedValue({} as never);
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={["/?gname=today"]}>
          <AppProvider>
            <Period />
          </AppProvider>
        </MemoryRouter>
      </QueryClientProvider>,
    );
    expect(screen.getByText("24-24")).toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(5 * 60_000));
    expect(screen.getByText("25-25")).toBeInTheDocument();
  });
});
