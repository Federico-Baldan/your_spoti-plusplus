import { describe, expect, it } from "vitest";
import { zonesWithSaved } from "./timezones";

describe("zonesWithSaved", () => {
  // Chrome lists Asia/Calcutta, the server stores its current name.
  it("adds the saved zone when the browser does not list it", () => {
    expect(
      zonesWithSaved(["Asia/Calcutta", "Europe/Rome"], "Asia/Kolkata"),
    ).toEqual(["Asia/Calcutta", "Asia/Kolkata", "Europe/Rome"]);
  });

  it("keeps the list when the saved zone is in it or unset", () => {
    const zones = ["Europe/Rome"];
    expect(zonesWithSaved(zones, "Europe/Rome")).toBe(zones);
    expect(zonesWithSaved(zones, undefined)).toBe(zones);
  });
});
