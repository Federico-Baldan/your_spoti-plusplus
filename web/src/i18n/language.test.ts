import { afterAll, afterEach, describe, expect, it, vi } from "vitest";
import { formatNumber } from "@/lib/format";
import i18n, { detectLanguage } from ".";

describe("language of the browser", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it.each([
    [["it-IT", "en"], "it"],
    [["it"], "it"],
    [["de-AT", "it"], "de"],
    [["it", "de"], "it"],
    // As before: another supported language beats English listed first.
    [["en-US", "de"], "de"],
    [["en-US", "it-CH"], "it"],
    [["fr-FR", "en"], "en"],
    [[], "en"],
  ])("%j → %s", (languages, want) => {
    vi.spyOn(navigator, "languages", "get").mockReturnValue(languages);
    expect(detectLanguage()).toBe(want);
  });

  it("keeps the stored choice", () => {
    localStorage.setItem("your_spoti:language", "it");
    vi.spyOn(navigator, "languages", "get").mockReturnValue(["de"]);
    expect(detectLanguage()).toBe("it");
  });
});

describe("Italian numbers", () => {
  afterAll(() => void i18n.changeLanguage("de"));

  it("are written the Italian way", async () => {
    await i18n.changeLanguage("it");
    expect(formatNumber(12345.5)).toBe("12.345,5");
    expect(i18n.t("common:language.it")).toBe("Italiano");
  });
});
