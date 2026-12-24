import { describe, expect, it } from "vitest";
import { ApiError } from "@/api/client";
import { errorText } from "@/components/States";
import i18n from "@/i18n";

describe("errorText", () => {
  it("translates the refusal of an oversized answer", async () => {
    await i18n.changeLanguage("it");
    const err = new ApiError(422, "ANSWER_TOO_LARGE", "server text");
    expect(errorText(err)).toContain("periodo più breve");
    await i18n.changeLanguage("en");
    expect(errorText(err)).toContain("shorter period");
  });
});
