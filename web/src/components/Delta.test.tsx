import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Delta } from "@/components/Kpi";
import i18n from "@/i18n";

const text = (node: React.ReactElement) =>
  render(node).container.textContent?.replace(/\s+/g, " ");

describe("Delta in Italian", () => {
  it("joins the article of the period to the preposition", async () => {
    await i18n.changeLanguage("it");
    expect(text(<Delta value={12} />)).toContain(
      "12% in più rispetto al periodo precedente",
    );
    const range = i18n.t("home:headline.previous", { range: "1–7 mar" });
    expect(text(<Delta value={-3} hint={range} />)).toContain(
      "3% in meno rispetto al periodo precedente di pari durata (1–7 mar)",
    );
    expect(text(<Delta value={0} />)).toContain("come il periodo precedente");
    await i18n.changeLanguage("de");
  });
});
