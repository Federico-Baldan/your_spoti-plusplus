import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { DEFAULT_FILTERS } from "@/lib/cleanup";
import { FilterPanel } from "./FilterPanel";

const panel = (skipped: boolean) =>
  render(
    <FilterPanel
      filters={{ ...DEFAULT_FILTERS, skipped }}
      onChange={() => {}}
      allowDuplicates={false}
      duplicateCount={0}
    />,
  );

// the choices that only count while "often skipped" is ticked
const dependent = () => [
  screen.getByRole("radio", { name: "Alle Skips" }),
  screen.getByRole("radio", { name: "Nur aus dieser Quelle" }),
  screen.getByRole("checkbox", {
    name: "Skips aus dem Datenexport mitzählen",
  }),
];

describe("FilterPanel", () => {
  it("takes the skip choices out of reach while the skip filter is off", () => {
    panel(false);
    for (const el of dependent()) expect(el.closest("[inert]")).not.toBeNull();
  });

  it("leaves them reachable while it is on", () => {
    panel(true);
    for (const el of dependent()) expect(el.closest("[inert]")).toBeNull();
  });
});
