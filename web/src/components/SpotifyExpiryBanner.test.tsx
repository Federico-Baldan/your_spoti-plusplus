import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { setDateLocale } from "@/lib/date";
import { SpotifyExpiryBanner } from "./SpotifyExpiryBanner";

const days = (n: number) => Date.now() + n * 24 * 60 * 60 * 1000;

describe("SpotifyExpiryBanner", () => {
  afterEach(() => setDateLocale("default"));

  it("warns in the last 30 days and offers to log in again", () => {
    setDateLocale("de-DE");
    render(<SpotifyExpiryBanner expiresAt={days(20)} />);
    expect(screen.getByRole("region")).toHaveTextContent(
      /Spotify-Anmeldung läuft am \d{2}\.\d{2}\.\d{4} ab/,
    );
    expect(
      screen.getByRole("button", { name: "Neu anmelden" }),
    ).toBeInTheDocument();
  });

  it.each([null, undefined, days(31)])("shows nothing for %s", (expiresAt) => {
    const { container } = render(<SpotifyExpiryBanner expiresAt={expiresAt} />);
    expect(container).toBeEmptyDOMElement();
  });
});
