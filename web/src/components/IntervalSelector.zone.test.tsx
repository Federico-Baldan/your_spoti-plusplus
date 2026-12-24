import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setDateZone } from "@/lib/date";
import { CustomRangeDialog } from "./IntervalSelector";

describe("custom range dialog", () => {
  afterEach(() => setDateZone(undefined));

  it("reads the entered days in the profile time zone", async () => {
    setDateZone("Pacific/Auckland");
    const onApply = vi.fn();
    render(
      <CustomRangeDialog
        initial={{
          start: new Date("2026-03-01T11:00:00Z"),
          end: new Date("2026-03-03T10:59:59.999Z"),
        }}
        onClose={() => {}}
        onApply={onApply}
      />,
    );
    expect(screen.getByLabelText("Von")).toHaveValue("2026-03-02");
    expect(screen.getByLabelText("Bis (einschließlich)")).toHaveValue(
      "2026-03-03",
    );
    await userEvent.click(
      screen.getByRole("button", { name: "Zeitraum übernehmen" }),
    );
    expect(onApply).toHaveBeenCalledWith(
      new Date("2026-03-01T11:00:00.000Z"),
      new Date("2026-03-03T10:59:59.999Z"),
    );
  });
});
