import { describe, expect, it } from "vitest";
import { loginErrorMessage } from "./Login";

// The codes HandleCallback of the server sends as ?error=.
describe("loginErrorMessage", () => {
  it("explains a cancelled login", () => {
    expect(loginErrorMessage("spotify_access_denied")).toBe(
      "Du hast die Anmeldung bei Spotify abgebrochen.",
    );
  });

  it.each(["state_missing", "state_mismatch"])(
    "explains an expired login (%s)",
    (code) => {
      expect(loginErrorMessage(code)).toMatch(/abgelaufen/);
    },
  );

  it("names the usual causes when Spotify refuses the account", () => {
    expect(loginErrorMessage("me")).toMatch(/User Management.*Premium/);
  });

  it.each(["exchange", "database", "session"])("shows the code %s", (code) => {
    expect(loginErrorMessage(code)).toContain(`(${code})`);
  });
});
