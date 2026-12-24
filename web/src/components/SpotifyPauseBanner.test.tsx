import { act, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SpotifyPauseBanner } from "./SpotifyPauseBanner";

afterEach(() => vi.useRealTimers());

describe("SpotifyPauseBanner", () => {
  it("says until when Spotify accepts no requests", () => {
    render(<SpotifyPauseBanner until={Date.now() + 3_600_000} />);
    expect(screen.getByRole("status")).toHaveTextContent(
      /Spotify nimmt bis .*\d{2}:\d{2}.* keine Anfragen an/,
    );
  });

  it.each([null, undefined, Date.now() - 1000])(
    "shows nothing for %s",
    (until) => {
      const { container } = render(<SpotifyPauseBanner until={until} />);
      expect(container).toBeEmptyDOMElement();
    },
  );

  it("goes away when the pause ends", () => {
    vi.useFakeTimers();
    render(<SpotifyPauseBanner until={Date.now() + 60_000} />);
    expect(screen.getByRole("status")).toBeInTheDocument();
    act(() => vi.advanceTimersByTime(60_000));
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });
});
